package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/store"
)

const maxSignLength = 24

var (
	errSign = errors.New("names on the rack can have up to 24 characters")
	errRack = errors.New("there are only two racks")
)

const (
	firstRack  = 1
	secondRack = 2
)

func fitsSign(name string) bool {
	return utf8.RuneCountInString(name) <= maxSignLength && !strings.ContainsFunc(name, unicode.IsControl)
}

// isInRack tells whether a device with this name can stand in a rack now.
func (s *Server) isInRack(device string) bool {
	kind, id, numbered := strings.Cut(device, "/")
	switch kind {
	case "firewall", "switch", "ups":
		return !numbered
	case "server":
		_, _, err := s.Monitor.Host(id)
		return !errors.Is(err, monitor.ErrUnknownServer)
	case "nas", "docker":
		number, err := strconv.Atoi(id)
		return (err == nil || device == "nas") && s.Monitor.NAS(number) != nil
	}
	return false
}

// saveSigns changes the names shown on the racks and the places of the devices.
// Servers and places that are not mentioned stay as they are.
func (s *Server) saveSigns(w http.ResponseWriter, r *http.Request) {
	var signs store.Signs
	if !s.readForm(w, r, &signs) {
		return
	}
	var names []string
	for _, name := range []*string{&signs.Firewall, &signs.Switch, &signs.UPS} {
		*name = strings.TrimSpace(*name)
		names = append(names, *name)
	}
	for id, name := range signs.Servers {
		if _, _, err := s.Monitor.Host(id); errors.Is(err, monitor.ErrUnknownServer) {
			s.result(w, nil, err)
			return
		}
		signs.Servers[id] = strings.TrimSpace(name)
		names = append(names, signs.Servers[id])
	}
	for id, name := range signs.NAS {
		if s.Monitor.NAS(id) == nil {
			s.reply(w, http.StatusNotFound, failure{monitor.ErrUnknownNAS.Error()})
			return
		}
		signs.NAS[id] = strings.TrimSpace(name)
		names = append(names, signs.NAS[id])
	}
	for device, rack := range signs.Racks {
		if !s.isInRack(device) {
			s.reply(w, http.StatusNotFound, failure{monitor.ErrUnknownNAS.Error()})
			return
		}
		switch rack {
		case firstRack:
			signs.Racks[device] = 0
		case secondRack:
		default:
			s.reply(w, http.StatusBadRequest, failure{errRack.Error()})
			return
		}
	}
	for _, name := range names {
		if !fitsSign(name) {
			s.reply(w, http.StatusBadRequest, failure{errSign.Error()})
			return
		}
	}
	if err := s.Monitor.ChangeSigns(signs); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
