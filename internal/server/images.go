package server

import "net/http"

// imageUpdates tells whether MagiRack looks for newer versions of apps.
func (s *Server) imageUpdates(w http.ResponseWriter, _ *http.Request) {
	s.reply(w, http.StatusOK, s.Images.Status())
}

func (s *Server) saveImageUpdates(w http.ResponseWriter, r *http.Request) {
	var form struct{ Automatic bool }
	if !s.readForm(w, r, &form) {
		return
	}
	if err := s.Images.SetAutomatic(form.Automatic); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// checkImages does not wait for the end of the search, which can take minutes.
func (s *Server) checkImages(w http.ResponseWriter, _ *http.Request) {
	s.Images.Check()
	w.WriteHeader(http.StatusNoContent)
}
