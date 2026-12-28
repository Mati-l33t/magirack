package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/Mati-l33t/magirack/internal/control"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/proxmox"
)

// LoadControl applies what the owner has turned on. It has to run once at the start.
func (s *Server) LoadControl() error {
	return s.Control.Load()
}

func (s *Server) guestControl(access control.GuestAccess) http.HandlerFunc {
	return s.withServer(func(w http.ResponseWriter, _ *http.Request, server int) {
		s.controlInfo(w, func() (control.Info, error) { return s.Control.Guests(server, access) })
	})
}

func (s *Server) controlInfo(w http.ResponseWriter, read func() (control.Info, error)) {
	info, err := read()
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.reply(w, http.StatusOK, info)
}

func (s *Server) enableGuestControl(access control.GuestAccess) http.HandlerFunc {
	return s.withServer(func(w http.ResponseWriter, r *http.Request, server int) {
		var form struct{ Code string }
		if !s.readForm(w, r, &form) {
			return
		}
		token, err := proxmox.ParseTokenCode(form.Code)
		if err != nil {
			s.reply(w, http.StatusBadRequest, failure{err.Error()})
			return
		}
		s.enableControl(w, r, func(ctx context.Context) error {
			return s.Control.EnableGuests(ctx, server, access, token)
		})
	})
}

func (s *Server) enableControl(w http.ResponseWriter, r *http.Request, enable func(context.Context) error) {
	ctx, cancel := context.WithTimeout(r.Context(), testTimeout)
	defer cancel()
	if err := enable(ctx); err != nil {
		s.refuseControl(w, err)
		return
	}
	s.changeControl(w, nil)
}

func (s *Server) disableGuestControl(access control.GuestAccess) http.HandlerFunc {
	return s.withServer(func(w http.ResponseWriter, _ *http.Request, server int) {
		s.changeControl(w, s.Control.DisableGuests(server, access))
	})
}

// changeControl applies a saved change.
func (s *Server) changeControl(w http.ResponseWriter, err error) {
	if err := errors.Join(err, s.LoadControl()); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) powerGuest(w http.ResponseWriter, r *http.Request) {
	var form struct{ Action string }
	if !s.readForm(w, r, &form) {
		return
	}
	guest, err := monitor.ParseGuest(r.PathValue("guest"))
	if err != nil {
		s.refuseControl(w, err)
		return
	}
	task, err := s.Control.PowerGuest(r.Context(), guest, form.Action, s.clientAddress(r))
	if err != nil {
		s.refuseControl(w, err)
		return
	}
	s.reply(w, http.StatusOK, struct {
		Task string `json:"task"`
	}{task})
}

func (s *Server) refuseControl(w http.ResponseWriter, err error) {
	var refused nas.RefusedError
	var code control.CodeError
	switch {
	case errors.As(err, &code):
		s.reply(w, http.StatusBadRequest, failure{code.Error()})
	case errors.Is(err, control.ErrTwoFactor), errors.Is(err, control.ErrOff), errors.Is(err, control.ErrNoServer):
		s.reply(w, http.StatusConflict, failure{err.Error()})
	case errors.Is(err, monitor.ErrUnknownGuest):
		s.reply(w, http.StatusNotFound, failure{err.Error()})
	case errors.As(err, &refused):
		s.reply(w, http.StatusBadGateway, failure{refused.Reason})
	default:
		s.Log.Warn("control failed", "error", err)
		s.reply(w, http.StatusBadGateway, failure{explainControl(err)})
	}
}

func explainControl(err error) string {
	switch {
	case errors.Is(err, proxmox.ErrUnauthorized):
		return "Proxmox does not accept this token. Run the commands again and paste the new code."
	case errors.Is(err, proxmox.ErrForbidden), errors.Is(err, proxmox.ErrNoControl):
		return "This token may not start and stop guests. Run the commands again and paste the new code."
	case errors.Is(err, proxmox.ErrNoConsole):
		return "This token may not open consoles. Run the commands again and paste the new code."
	case errors.Is(err, nas.ErrUnauthorized), errors.Is(err, nas.ErrReport):
		return "The server does not accept orders from MagiRack yet. Run the commands on it and try again."
	case errors.Is(err, nas.ErrIdentity):
		return "Another server answers at this address."
	default:
		return "The server does not answer."
	}
}
