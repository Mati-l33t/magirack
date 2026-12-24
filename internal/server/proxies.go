package server

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
)

const (
	proxiesSetting = "trusted-proxies"
	mostProxies    = 20
)

// savedProxies are the reverse proxies that the owner trusts in the browser, in
// addition to those of the configuration file.
type savedProxies struct {
	mu   sync.RWMutex
	list []netip.Addr
}

func (p *savedProxies) all() []netip.Addr {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.list
}

type proxyInfo struct {
	// Saved can be forgotten in the browser.
	Saved []netip.Addr `json:"saved"`
	// Unknown is the proxy in front of the browser that asks, until it is trusted.
	Unknown string `json:"unknown,omitempty"`
}

// LoadProxies has to run before the first request.
func (s *Server) LoadProxies() error {
	_, err := s.Store.Setting(proxiesSetting, &s.proxies.list)
	return err
}

func (s *Server) throughProxy(r *http.Request) bool {
	address := remoteAddress(r)
	return slices.Contains(s.Proxies, address) || slices.Contains(s.proxies.all(), address)
}

// forwardedFor is what the last proxy says about its visitor.
func forwardedFor(r *http.Request) (netip.Addr, bool) {
	hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	address, err := netip.ParseAddr(strings.TrimSpace(hops[len(hops)-1]))
	return address.Unmap(), err == nil
}

func (s *Server) unknownProxy(r *http.Request) (address netip.Addr, found bool) {
	_, forwarded := forwardedFor(r)
	address = remoteAddress(r)
	return address, forwarded && address.IsValid() && !s.throughProxy(r)
}

func (s *Server) proxyInfo(w http.ResponseWriter, r *http.Request) {
	info := proxyInfo{Saved: append([]netip.Addr{}, s.proxies.all()...)}
	if address, found := s.unknownProxy(r); found {
		info.Unknown = address.String()
	}
	s.reply(w, http.StatusOK, info)
}

// trustProxy trusts the proxy that passes on this request. The browser cannot
// name another one.
func (s *Server) trustProxy(w http.ResponseWriter, r *http.Request) {
	address, found := s.unknownProxy(r)
	if !found {
		s.reply(w, http.StatusConflict, failure{"there is no new reverse proxy in front of this page"})
		return
	}
	added := s.changeProxies(w, func(list []netip.Addr) []netip.Addr {
		if slices.Contains(list, address) {
			return list
		}
		return append(list[max(0, len(list)-mostProxies+1):], address)
	})
	if !added {
		return
	}
	// Now it is known whether the page is encrypted, so the cookie can say it too.
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		http.SetCookie(w, s.cookie(r, cookie.Value, sessionSeconds))
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) forgetProxy(w http.ResponseWriter, r *http.Request) {
	changed := s.changeProxies(w, func(list []netip.Addr) []netip.Addr {
		return slices.DeleteFunc(list, func(address netip.Addr) bool { return address.String() == r.PathValue("address") })
	})
	if changed {
		w.WriteHeader(http.StatusNoContent)
	}
}

// changeProxies saves a changed copy of the list. It answers the request when that fails.
func (s *Server) changeProxies(w http.ResponseWriter, change func([]netip.Addr) []netip.Addr) bool {
	s.proxies.mu.Lock()
	defer s.proxies.mu.Unlock()
	list := change(slices.Clone(s.proxies.list))
	if err := s.Store.SaveSetting(proxiesSetting, list); err != nil {
		s.internalError(w, err)
		return false
	}
	s.proxies.list = list
	return true
}
