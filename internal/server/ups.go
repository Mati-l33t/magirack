package server

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/nut"
)

// UPSSetting is where the connection to NUT is saved.
const UPSSetting = "ups"

type upsInfo struct {
	Connected bool   `json:"connected"`
	Address   string `json:"address"`
	// Name is the one that NUT gives the UPS.
	Name    string           `json:"name"`
	Model   string           `json:"model"`
	Problem *monitor.Problem `json:"problem"`
}

func (s *Server) upsInfo(w http.ResponseWriter, _ *http.Request) {
	var info upsInfo
	var saved nut.Connection
	var err error
	if info.Connected, err = s.Store.Setting(UPSSetting, &saved); err != nil {
		s.internalError(w, err)
		return
	}
	if info.Connected {
		info.Address, info.Name = saved.Address(), saved.Name
	}
	if current := s.Monitor.UPS(); current != nil {
		info.Model, info.Problem = current.Model, current.Problem
	}
	s.reply(w, http.StatusOK, info)
}

// connectUPS reads the UPS once before saving the connection.
func (s *Server) connectUPS(w http.ResponseWriter, r *http.Request) {
	var form struct{ Address, Name string }
	if !s.readForm(w, r, &form) {
		return
	}
	connection, err := nut.Parse(form.Address, form.Name)
	if errors.Is(err, nut.ErrAddress) {
		s.reply(w, http.StatusBadRequest, failure{"Enter the address of the computer with NUT, for example 192.168.1.10."})
		return
	}
	if err == nil {
		ctx, cancel := context.WithTimeout(r.Context(), snmpTestTimeout)
		defer cancel()
		connection, err = nut.Test(ctx, connection)
	}
	if err != nil {
		s.Log.Warn("connecting to the UPS failed", "error", err)
		s.reply(w, http.StatusBadGateway, failure{explainUPS(err)})
		return
	}
	if err := s.Store.SaveSetting(UPSSetting, connection); err != nil {
		s.internalError(w, err)
		return
	}
	s.Monitor.ConnectUPS(&connection)
	w.WriteHeader(http.StatusNoContent)
}

func explainUPS(err error) string {
	var several *nut.SeveralError
	switch {
	case errors.As(err, &several):
		return "NUT knows more than one UPS there. Enter the name of the one you want: " + strings.Join(several.Names, ", ") + "."
	case errors.Is(err, nut.ErrNone):
		return "NUT answers, but does not know this UPS. Check its name in ups.conf."
	case errors.Is(err, nut.ErrDriver):
		return "NUT answers, but has no contact with the UPS. Check the cable and the driver."
	default:
		return "NUT does not answer. Check the address, that NUT runs there and that it listens in the network (LISTEN in upsd.conf)."
	}
}

func (s *Server) disconnectUPS(w http.ResponseWriter, _ *http.Request) {
	if err := s.Store.DeleteSetting(UPSSetting); err != nil {
		s.internalError(w, err)
		return
	}
	s.Monitor.ConnectUPS(nil)
	w.WriteHeader(http.StatusNoContent)
}

// powerCuts lists when the mains were gone.
func (s *Server) powerCuts(w http.ResponseWriter, _ *http.Request) {
	cuts, err := s.Power.Cuts()
	s.recorded(w, cuts, err)
}
