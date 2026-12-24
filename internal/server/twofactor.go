package server

import (
	"fmt"
	"net/http"
	"strings"

	"rsc.io/qr"
)

func (s *Server) twoFactor(w http.ResponseWriter, _ *http.Request) {
	state, err := s.Auth.TwoFactor()
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.reply(w, http.StatusOK, state)
}

// twoFactorSetup is what an authenticator app needs.
type twoFactorSetup struct {
	// Secret is for typing by hand.
	Secret string `json:"secret"`
	// Path draws the dark squares of the QR code in an SVG image of this size.
	Path string `json:"path"`
	Size int    `json:"size"`
}

func (s *Server) prepareTwoFactor(w http.ResponseWriter, r *http.Request) {
	secret, address, err := s.Auth.PrepareTwoFactor()
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	code, err := qr.Encode(address, qr.M)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.reply(w, http.StatusOK, twoFactorSetup{Secret: secret, Path: squares(code), Size: code.Size})
}

func squares(code *qr.Code) string {
	var path strings.Builder
	for y := range code.Size {
		for x := range code.Size {
			if code.Black(x, y) {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	return path.String()
}

func (s *Server) enableTwoFactor(w http.ResponseWriter, r *http.Request) {
	var form struct{ Password, Code string }
	if !s.readForm(w, r, &form) {
		return
	}
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		s.internalError(w, err)
		return
	}
	codes, err := s.Auth.EnableTwoFactor(s.clientAddress(r), cookie.Value, form.Password, form.Code)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	if err := s.LoadControl(); err != nil {
		s.internalError(w, err)
		return
	}
	s.reply(w, http.StatusOK, struct {
		RecoveryCodes []string `json:"recoveryCodes"`
	}{codes})
}

func (s *Server) disableTwoFactor(w http.ResponseWriter, r *http.Request) {
	var form struct{ Password, Code string }
	if !s.readForm(w, r, &form) {
		return
	}
	if err := s.Auth.DisableTwoFactor(s.clientAddress(r), form.Password, form.Code); err != nil {
		s.refuse(w, r, err)
		return
	}
	if err := s.LoadControl(); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
