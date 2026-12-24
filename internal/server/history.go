package server

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Mati-l33t/magirack/internal/history"
)

// course returns how the recorded values of a device went.
func (s *Server) course(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	points, err := s.History.Course(query.Get("device"), query.Get("range"))
	s.recorded(w, points, err)
}

func (s *Server) recorded(w http.ResponseWriter, value any, err error) {
	switch {
	case errors.Is(err, history.ErrUnknownRange):
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
	case err != nil:
		s.internalError(w, err)
	default:
		s.reply(w, http.StatusOK, value)
	}
}

// moments returns the state of the rack at several times. The answer is large
// and repeats itself, so it is compressed.
func (s *Server) moments(w http.ResponseWriter, r *http.Request) {
	list, err := s.History.Moments(number(r, "from", 0), number(r, "step", 0), int(number(r, "count", 0)))
	if err != nil || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		s.recorded(w, list, err)
		return
	}
	header := w.Header()
	header.Set("Content-Type", "application/json")
	header.Set("Content-Encoding", "gzip")
	header.Set("Cache-Control", "no-store")
	compressed := gzip.NewWriter(w)
	if err := errors.Join(json.NewEncoder(compressed).Encode(list), compressed.Close()); err != nil {
		s.Log.Debug("sending a reply", "error", err)
	}
}

func (s *Server) historySize(w http.ResponseWriter, _ *http.Request) {
	size, err := s.Store.HistorySize()
	s.recorded(w, size, err)
}
