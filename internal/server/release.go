package server

import (
	"errors"
	"net/http"

	"github.com/Mati-l33t/magirack/internal/update"
)

// release tells which version runs and whether there is a newer one.
func (s *Server) release(w http.ResponseWriter, _ *http.Request) {
	status, err := s.Updates.Status()
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.reply(w, http.StatusOK, status)
}

func (s *Server) checkRelease(w http.ResponseWriter, r *http.Request) {
	s.Updates.Check(r.Context())
	s.release(w, r)
}

func (s *Server) saveUpdateChoice(w http.ResponseWriter, r *http.Request) {
	var form struct{ Automatic bool }
	if !s.readForm(w, r, &form) {
		return
	}
	if err := s.Updates.SetAutomatic(form.Automatic); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) installRelease(w http.ResponseWriter, r *http.Request) {
	err := s.Updates.Install()
	switch {
	case errors.Is(err, update.ErrNothingNew), errors.Is(err, update.ErrNotSupported):
		s.reply(w, http.StatusConflict, failure{err.Error()})
	case err != nil:
		s.internalError(w, err)
	default:
		s.Log.Info("update requested", "address", s.clientAddress(r))
		w.WriteHeader(http.StatusNoContent)
	}
}
