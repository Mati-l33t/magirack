package server

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Mati-l33t/magirack/internal/store"
	"github.com/Mati-l33t/magirack/internal/websites"
)

const (
	websitesSetting   = "websites"
	mostWebsites      = 50
	longestWebsite    = 40
	unknownWebsite    = "this website is not watched any more"
	websiteNameTooBig = "the name can have up to 40 characters"
)

type savedWebsites struct {
	// Last is the highest number so far. It is not used again, because the
	// history of a removed website stays for a while.
	Last  int             `json:"last"`
	Sites []websites.Site `json:"sites"`
}

// SavedWebsites returns the websites to watch.
func SavedWebsites(database *store.Store) ([]websites.Site, error) {
	var saved savedWebsites
	_, err := database.Setting(websitesSetting, &saved)
	return saved.Sites, err
}

func (s *Server) websites(w http.ResponseWriter, _ *http.Request) {
	sites, err := SavedWebsites(s.Store)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.reply(w, http.StatusOK, append([]websites.Site{}, sites...))
}

func (s *Server) addWebsite(w http.ResponseWriter, r *http.Request) {
	site, ok := s.readWebsite(w, r, websites.Site{})
	if !ok {
		return
	}
	s.updateWebsites(w, func(saved *savedWebsites) (int, string) {
		if len(saved.Sites) >= mostWebsites {
			return http.StatusConflict, "MagiRack can watch up to 50 websites"
		}
		saved.Last++
		site.ID = saved.Last
		saved.Sites = append(saved.Sites, site)
		return 0, ""
	})
}

func (s *Server) changeWebsite(w http.ResponseWriter, r *http.Request) {
	sites, err := SavedWebsites(s.Store)
	if err != nil {
		s.internalError(w, err)
		return
	}
	index := indexOfWebsite(sites, r)
	if index < 0 {
		s.reply(w, http.StatusNotFound, failure{unknownWebsite})
		return
	}
	site, ok := s.readWebsite(w, r, sites[index])
	if !ok {
		return
	}
	s.updateWebsites(w, func(saved *savedWebsites) (int, string) {
		index := indexOfWebsite(saved.Sites, r)
		if index < 0 {
			return http.StatusNotFound, unknownWebsite
		}
		saved.Sites[index] = site
		return 0, ""
	})
}

func (s *Server) removeWebsite(w http.ResponseWriter, r *http.Request) {
	s.updateWebsites(w, func(saved *savedWebsites) (int, string) {
		index := indexOfWebsite(saved.Sites, r)
		if index < 0 {
			return http.StatusNotFound, unknownWebsite
		}
		saved.Sites = slices.Delete(saved.Sites, index, index+1)
		return 0, ""
	})
}

func indexOfWebsite(sites []websites.Site, r *http.Request) int {
	id, err := strconv.Atoi(r.PathValue("website"))
	return slices.IndexFunc(sites, func(site websites.Site) bool { return err == nil && site.ID == id })
}

// readWebsite checks a new address once, so that a typing error does not look
// like a website that is down.
func (s *Server) readWebsite(w http.ResponseWriter, r *http.Request, before websites.Site) (site websites.Site, ok bool) {
	var form struct{ Name, Address string }
	if !s.readForm(w, r, &form) {
		return site, false
	}
	site = before
	site.Name = strings.TrimSpace(form.Name)
	if utf8.RuneCountInString(site.Name) > longestWebsite || strings.ContainsFunc(site.Name, unicode.IsControl) {
		s.reply(w, http.StatusBadRequest, failure{websiteNameTooBig})
		return site, false
	}
	if address := strings.TrimSpace(form.Address); before.URL == "" || address != before.URL {
		addresses, err := websites.Parse(address)
		if err != nil {
			s.reply(w, http.StatusBadRequest, failure{err.Error()})
			return site, false
		}
		found, answer, err := websites.Find(r.Context(), addresses)
		if err != nil {
			s.Log.Info("checking a new website failed", "error", err)
			s.reply(w, http.StatusBadGateway, failure{explainWebsite(err)})
			return site, false
		}
		site.URL, site.OwnCertificate = found, answer.Certificate != nil && !answer.Certificate.Trusted
	} else if s.Monitor.HasNewCertificate(site.ID) {
		// Saving it again is how the owner accepts a certificate of their own.
		site.OwnCertificate = true
	}
	if site.Name == "" {
		site.Name = usualName(site.URL)
	}
	return site, true
}

// usualName is the host, or as much of it as fits.
func usualName(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return address
	}
	name := []rune(parsed.Host)
	return string(name[:min(len(name), longestWebsite)])
}

func explainWebsite(err error) string {
	var status websites.StatusError
	switch reason := websites.Reason(err); {
	case errors.As(err, &status) && status == http.StatusNotFound:
		return "The server answers, but there is no page at this address (error 404). Enter the address that you open in the browser."
	case errors.As(err, &status):
		return "The website answers with an error (" + strconv.Itoa(int(status)) + "). Try again when it works."
	default:
		return "MagiRack cannot open this address: " + strings.ToLower(reason) + ". Check it, and whether MagiRack can reach it from its own network."
	}
}

// updateWebsites saves a change and passes it on. The change can refuse with a
// status and an explanation.
func (s *Server) updateWebsites(w http.ResponseWriter, change func(*savedWebsites) (status int, problem string)) {
	s.websiteMu.Lock()
	defer s.websiteMu.Unlock()
	var saved savedWebsites
	if _, err := s.Store.Setting(websitesSetting, &saved); err != nil {
		s.internalError(w, err)
		return
	}
	if status, problem := change(&saved); problem != "" {
		s.reply(w, status, failure{problem})
		return
	}
	if err := s.Store.SaveSetting(websitesSetting, saved); err != nil {
		s.internalError(w, err)
		return
	}
	s.Monitor.SetWebsites(saved.Sites)
	w.WriteHeader(http.StatusNoContent)
}
