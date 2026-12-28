package server

import "net/http"

// viewLogin tells whether there is a second password that can only look.
func (s *Server) viewLogin(w http.ResponseWriter, _ *http.Request) {
	enabled, err := s.Auth.ViewOnly()
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.reply(w, http.StatusOK, struct {
		Enabled bool `json:"enabled"`
	}{enabled})
}

func (s *Server) saveViewLogin(w http.ResponseWriter, r *http.Request) {
	var form struct{ Current, Password string }
	if !s.readForm(w, r, &form) {
		return
	}
	if err := s.Auth.SetViewPassword(s.clientAddress(r), form.Current, form.Password); err != nil {
		s.refuse(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) removeViewLogin(w http.ResponseWriter, _ *http.Request) {
	if err := s.Auth.RemoveViewPassword(); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
