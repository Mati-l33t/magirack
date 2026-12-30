package server

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/Mati-l33t/magirack/internal/icons"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	maxNameLength = 60
	maxLinkLength = 2000
	maxApps       = 24
)

var (
	errName = errors.New("names can have up to 60 characters")
	errApps = errors.New("there can be up to 24 apps")
	errLink = errors.New("links have to start with http:// or https://")
)

func (s *Server) saveProfile(w http.ResponseWriter, r *http.Request) {
	guest, err := monitor.ParseGuest(r.PathValue("guest"))
	if err == nil {
		_, err = s.Monitor.Guest(guest)
	}
	if err != nil {
		s.result(w, nil, err)
		return
	}
	var profile store.Profile
	if !s.readForm(w, r, &profile) {
		return
	}
	profile.Icon = ""
	if !s.prepare(w, r, &profile) {
		return
	}
	if err := s.Store.SaveProfile(guest, profile); err != nil {
		s.internalError(w, err)
		return
	}
	s.cleanIcons()
	s.Monitor.SetProfile(guest, profile)
	w.WriteHeader(http.StatusNoContent)
}

// saveNASProfile changes the name, icon and links of a container or machine on
// a NAS or a Docker server.
func (s *Server) saveNASProfile(w http.ResponseWriter, r *http.Request) {
	var form struct {
		store.NASItem
		Profile store.Profile
	}
	if !s.readForm(w, r, &form) {
		return
	}
	if !s.Monitor.HasItem(form.NASItem) {
		s.reply(w, http.StatusNotFound, failure{"This is no longer on the server."})
		return
	}
	if !s.prepare(w, r, &form.Profile) {
		return
	}
	if err := s.Store.SaveNASProfile(form.NASItem, form.Profile); err != nil {
		s.internalError(w, err)
		return
	}
	s.cleanIcons()
	s.Monitor.SetNASProfile(form.NASItem, form.Profile)
	w.WriteHeader(http.StatusNoContent)
}

// prepare checks a profile and keeps its icons. It has replied when it returns false.
func (s *Server) prepare(w http.ResponseWriter, r *http.Request, profile *store.Profile) bool {
	if err := clean(profile); err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return false
	}
	var used []string
	if profile.Icon != "" {
		used = append(used, profile.Icon)
	}
	for _, app := range profile.Apps {
		if app.Icon != "" {
			used = append(used, app.Icon)
		}
	}
	if err := s.Icons.Keep(r.Context(), used); err != nil {
		s.iconError(w, err)
		return false
	}
	return true
}

func (s *Server) cleanIcons() {
	if err := s.Icons.Clean(); err != nil {
		s.Log.Warn("removing unused icons", "error", err)
	}
}

// clean trims the input and allows web links only, so a saved link can never run a script.
func clean(profile *store.Profile) error {
	profile.Name = strings.TrimSpace(profile.Name)
	if utf8.RuneCountInString(profile.Name) > maxNameLength {
		return errName
	}
	if len(profile.Apps) > maxApps {
		return errApps
	}
	for index := range profile.Apps {
		app := &profile.Apps[index]
		app.Name, app.URL = strings.TrimSpace(app.Name), strings.TrimSpace(app.URL)
		if app.Name == "" || utf8.RuneCountInString(app.Name) > maxNameLength {
			return errName
		}
		link, err := url.Parse(app.URL)
		if err != nil || link.Scheme != "http" && link.Scheme != "https" || link.Host == "" || len(app.URL) > maxLinkLength {
			return errLink
		}
	}
	return nil
}

func (s *Server) searchIcons(w http.ResponseWriter, r *http.Request) {
	found, err := s.Icons.Search(r.Context(), r.URL.Query().Get("search"))
	if err != nil {
		s.iconError(w, err)
		return
	}
	s.reply(w, http.StatusOK, found)
}

func (s *Server) icon(w http.ResponseWriter, r *http.Request) {
	icon, err := s.Icons.Icon(r.Context(), r.PathValue("id"))
	if err != nil {
		s.iconError(w, err)
		return
	}
	// SVG files can contain scripts. The sandbox stops them even when the file is opened directly.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; sandbox")
	w.Header().Set("Content-Type", icon.MediaType)
	w.Header().Set("Cache-Control", "private, max-age=604800")
	w.Write(icon.Content)
}

func (s *Server) uploadIcon(w http.ResponseWriter, r *http.Request) {
	content, err := io.ReadAll(http.MaxBytesReader(w, r.Body, icons.MaxUploadSize))
	if err != nil {
		s.reply(w, http.StatusRequestEntityTooLarge, failure{"the image can be up to 1 MB"})
		return
	}
	id, err := s.Icons.Upload(content)
	if err != nil {
		s.iconError(w, err)
		return
	}
	s.reply(w, http.StatusOK, map[string]string{"id": id})
}

func (s *Server) iconError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, icons.ErrUnknown):
		s.reply(w, http.StatusNotFound, failure{icons.ErrUnknown.Error()})
	case errors.Is(err, icons.ErrUnsupported):
		s.reply(w, http.StatusUnsupportedMediaType, failure{icons.ErrUnsupported.Error()})
	case errors.Is(err, icons.ErrHeavy):
		s.reply(w, http.StatusUnsupportedMediaType, failure{icons.ErrHeavy.Error()})
	case errors.Is(err, icons.ErrUnavailable):
		s.Log.Warn("loading icons", "error", err)
		s.reply(w, http.StatusBadGateway, failure{icons.ErrUnavailable.Error()})
	default:
		s.internalError(w, err)
	}
}
