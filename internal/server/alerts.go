package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Mati-l33t/magirack/internal/alerts"
	"github.com/Mati-l33t/magirack/internal/monitor"
)

// alertInfo is what the settings page shows. It never contains a secret.
type alertInfo struct {
	Targets   []alerts.TargetInfo `json:"targets"`
	Heartbeat alerts.Heartbeat    `json:"heartbeat"`
	Options   alerts.Options      `json:"options"`
	Rules     monitor.Rules       `json:"rules"`
}

func (s *Server) alertSettings(w http.ResponseWriter, _ *http.Request) {
	options, rules := s.Alerts.Options()
	s.reply(w, http.StatusOK, alertInfo{s.Sender.Targets(), s.Sender.Heartbeat(), options, rules})
}

func (s *Server) saveAlertSettings(w http.ResponseWriter, r *http.Request) {
	var form struct {
		Options alerts.Options
		Rules   monitor.Rules
	}
	if !s.readForm(w, r, &form) {
		return
	}
	if err := s.Alerts.Change(form.Options, form.Rules); err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return
	}
	s.Monitor.SetRules(form.Rules)
	w.WriteHeader(http.StatusNoContent)
}

// done replies to a change of the places that messages go to. Its errors are
// written for the owner.
func (s *Server) done(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, alerts.ErrUnknownTarget), errors.Is(err, alerts.ErrNoAlert):
		s.reply(w, http.StatusNotFound, failure{err.Error()})
	default:
		s.reply(w, http.StatusBadGateway, failure{err.Error()})
	}
}

func (s *Server) addAlertTarget(w http.ResponseWriter, r *http.Request) {
	var form struct {
		Kind, Name, Address, Secret, User, From, To string
		Serious                                     bool
	}
	if !s.readForm(w, r, &form) {
		return
	}
	options, _ := s.Alerts.Options()
	target := alerts.Target{
		Kind: form.Kind, Name: form.Name, Address: form.Address, Secret: form.Secret,
		User: form.User, From: form.From, To: form.To, Serious: form.Serious,
	}
	s.done(w, s.Sender.Add(r.Context(), target, options))
}

func (s *Server) changeAlertTarget(w http.ResponseWriter, r *http.Request) {
	var form struct{ Serious bool }
	if s.readForm(w, r, &form) {
		s.done(w, s.Sender.Change(r.PathValue("target"), form.Serious))
	}
}

func (s *Server) removeAlertTarget(w http.ResponseWriter, r *http.Request) {
	s.done(w, s.Sender.Remove(r.PathValue("target")))
}

func (s *Server) testAlertTarget(w http.ResponseWriter, r *http.Request) {
	options, _ := s.Alerts.Options()
	s.done(w, s.Sender.Test(r.Context(), r.PathValue("target"), options))
}

func (s *Server) saveHeartbeat(w http.ResponseWriter, r *http.Request) {
	var form struct{ Address string }
	if s.readForm(w, r, &form) {
		s.done(w, s.Sender.SetHeartbeat(r.Context(), form.Address))
	}
}

// muteAlert hides an alert for some hours, or until it is solved.
func (s *Server) muteAlert(w http.ResponseWriter, r *http.Request) {
	var form struct {
		Key   string
		Hours int
	}
	if !s.readForm(w, r, &form) {
		return
	}
	s.done(w, s.Alerts.Mute(form.Key, min(max(form.Hours, 0), 24*365)))
	s.Monitor.Refresh()
}

func (s *Server) unmuteAlert(w http.ResponseWriter, r *http.Request) {
	var form struct{ Key string }
	if s.readForm(w, r, &form) {
		s.done(w, s.Alerts.Unmute(form.Key))
		s.Monitor.Refresh()
	}
}

// pastAlerts lists the alerts of a period, which ends now when nothing else is given.
func (s *Server) pastAlerts(w http.ResponseWriter, r *http.Request) {
	from, to := number(r, "from", 0), number(r, "to", time.Now().Unix())
	list, err := s.Alerts.List(from, to)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.reply(w, http.StatusOK, list)
}

func number(r *http.Request, name string, otherwise int64) int64 {
	value, err := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	if err != nil {
		return otherwise
	}
	return value
}
