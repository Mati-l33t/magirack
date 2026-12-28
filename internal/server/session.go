package server

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/auth"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	sessionCookie = "magirack_session"
	// keyHeader has the other half of the session, see auth.Session.
	keyHeader = "X-Session-Key"
	// socketProtocol stands before the key when a WebSocket is opened, because
	// browsers cannot add headers there.
	socketProtocol = "magirack"

	sessionSeconds = int(auth.SessionLifetime / time.Second)
)

type sessionKey struct {
	Key string `json:"key"`
}

type sessionState struct {
	SetupNeeded bool `json:"setupNeeded"`
	SignedIn    bool `json:"signedIn"`
	// ViewOnly means that this browser may look and nothing else.
	ViewOnly bool `json:"viewOnly"`
	// Brand is only for somebody who is signed in.
	Brand store.Brand `json:"brand"`
	// Docker decides which commands the sign-in page shows.
	Docker bool `json:"docker"`
}

// codeQuestion is the answer to a correct password while two-factor login is on.
type codeQuestion struct {
	Error      string `json:"error"`
	CodeNeeded bool   `json:"codeNeeded"`
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	needed, err := s.Auth.SetupNeeded()
	if err != nil {
		s.internalError(w, err)
		return
	}
	access := s.access(r)
	state := sessionState{SetupNeeded: needed, SignedIn: access != auth.NoAccess, ViewOnly: access == auth.ViewAccess, Docker: s.Isolated}
	if state.SignedIn {
		if state.Brand, err = s.Store.Brand(); err != nil {
			s.internalError(w, err)
			return
		}
	}
	s.reply(w, http.StatusOK, state)
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var form struct{ Code, Password string }
	if !s.readForm(w, r, &form) {
		return
	}
	session, err := s.Auth.Setup(s.clientAddress(r), form.Code, form.Password)
	s.startSession(w, r, session, err)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var form struct{ Password, Code string }
	if !s.readForm(w, r, &form) {
		return
	}
	session, err := s.Auth.Login(s.clientAddress(r), form.Password, form.Code)
	if errors.Is(err, auth.ErrCodeNeeded) {
		s.reply(w, http.StatusUnauthorized, codeQuestion{Error: err.Error(), CodeNeeded: true})
		return
	}
	s.startSession(w, r, session, err)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var form struct{ Current, Next string }
	if !s.readForm(w, r, &form) {
		return
	}
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if err := s.Auth.ChangePassword(s.clientAddress(r), cookie.Value, form.Current, form.Next); err != nil {
		s.refuse(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := s.Auth.Logout(cookie.Value); err != nil {
			s.internalError(w, err)
			return
		}
	}
	http.SetCookie(w, s.cookie(r, "", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) readForm(w http.ResponseWriter, r *http.Request, form any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodySize)).Decode(form); err != nil {
		s.reply(w, http.StatusBadRequest, failure{"the request is not valid"})
		return false
	}
	return true
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, session auth.Session, err error) {
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	http.SetCookie(w, s.cookie(r, session.Token, sessionSeconds))
	s.reply(w, http.StatusOK, sessionKey{session.Key})
}

// refuse explains why a password or setup code was not accepted.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request, err error) {
	var paused auth.PausedError
	switch {
	case errors.As(err, &paused):
		w.Header().Set("Retry-After", strconv.Itoa(paused.Seconds()))
		s.reply(w, http.StatusTooManyRequests, failure{err.Error()})
	case errors.Is(err, auth.ErrWrongPassword), errors.Is(err, auth.ErrWrongCode), errors.Is(err, auth.ErrWrongTwoFactor):
		s.Log.Warn("failed sign-in", "address", s.clientAddress(r), "reason", err)
		s.reply(w, http.StatusForbidden, failure{err.Error()})
	case errors.Is(err, auth.ErrPassword), errors.Is(err, auth.ErrSamePassword):
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
	case errors.Is(err, auth.ErrCodeNeeded):
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
	case errors.Is(err, auth.ErrSetupDone), errors.Is(err, auth.ErrNoTwoFactor), errors.Is(err, auth.ErrTwoFactorOn):
		s.reply(w, http.StatusConflict, failure{err.Error()})
	default:
		s.internalError(w, err)
	}
}

func (s *Server) internalError(w http.ResponseWriter, err error) {
	s.Log.Error("request failed", "error", err)
	s.reply(w, http.StatusInternalServerError, failure{"something went wrong, see the server log"})
}

func (s *Server) cookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   s.encrypted(r),
	}
}

func (s *Server) access(r *http.Request) auth.Access {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return auth.NoAccess
	}
	access, err := s.Auth.Access(auth.Session{Token: cookie.Value, Key: keyOf(r)})
	if err != nil {
		s.Log.Error("checking a session", "error", err)
		return auth.NoAccess
	}
	return access
}

func (s *Server) validSession(r *http.Request) bool {
	return s.access(r) != auth.NoAccess
}

func keyOf(r *http.Request) string {
	if protocol, key, found := strings.Cut(r.Header.Get("Sec-WebSocket-Protocol"), ","); found && protocol == socketProtocol {
		return strings.TrimSpace(key)
	}
	return r.Header.Get(keyHeader)
}

// forPictures needs the cookie only, because the page cannot add a key to the
// address of a picture.
func (s *Server) forPictures(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err == nil {
			var known bool
			if known, err = s.Auth.Known(cookie.Value); err == nil && known {
				next(w, r)
				return
			}
		}
		s.reply(w, http.StatusUnauthorized, failure{"sign in first"})
	}
}

// allow lets in who is signed in with at least this access.
func (s *Server) allow(needed auth.Access, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch access := s.access(r); {
		case access == auth.NoAccess:
			s.reply(w, http.StatusUnauthorized, failure{"sign in first"})
		case access < needed:
			s.reply(w, http.StatusForbidden, failure{"this login can only look"})
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func (s *Server) encrypted(r *http.Request) bool {
	return r.TLS != nil || s.throughProxy(r) && r.Header.Get("X-Forwarded-Proto") == "https"
}

// clientAddress believes a forwarded address only when it comes from a trusted proxy.
func (s *Server) clientAddress(r *http.Request) string {
	if s.throughProxy(r) {
		if address, found := forwardedFor(r); found {
			return address.String()
		}
	}
	return remoteAddress(r).String()
}

func remoteAddress(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	address, _ := netip.ParseAddr(host)
	return address.Unmap()
}
