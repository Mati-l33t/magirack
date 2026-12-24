// Package auth protects the app with one administrator account.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	SessionLifetime   = 30 * 24 * time.Hour
	MinPasswordLength = 10
	maxPasswordLength = 256
)

var (
	ErrWrongPassword = errors.New("wrong password")
	ErrWrongCode     = errors.New("wrong setup code")
	ErrPassword      = fmt.Errorf("the password needs at least %d characters", MinPasswordLength)
	ErrSetupDone     = errors.New("the account already exists")
)

// PausedError is returned after too many failed attempts.
type PausedError struct {
	Wait time.Duration
}

func (e PausedError) Error() string {
	return fmt.Sprintf("too many attempts, try again in %d seconds", e.Seconds())
}

func (e PausedError) Seconds() int {
	return int(e.Wait/time.Second) + 1
}

// Session is what a browser gets when it signs in.
type Session struct {
	// Token is in a cookie, which scripts cannot read. Browsers also send it to
	// other apps on the same computer, because cookies do not care about ports.
	Token string
	// Key is kept by the page itself, so those apps never see it.
	Key string
}

type Auth struct {
	store    *store.Store
	throttle *throttle
	now      func() time.Time
	// hashing limits memory use, because every password check is expensive.
	hashing sync.Mutex

	// pending is the secret of a two-factor setup that is not finished yet.
	pending   string
	pendingMu sync.Mutex
}

func New(store *store.Store) *Auth {
	return &Auth{store: store, throttle: newThrottle(), now: time.Now}
}

// SetupCode returns the code that proves access to the machine. It stays the
// same until there is an account, and is empty from then on.
func (a *Auth) SetupCode() (string, error) {
	needed, err := a.SetupNeeded()
	if err != nil || !needed {
		return "", err
	}
	return a.store.SetupCode(newGroupedCode())
}

func (a *Auth) SetupNeeded() (bool, error) {
	hash, err := a.store.PasswordHash()
	return hash == "", err
}

// Setup creates the account and signs in.
func (a *Auth) Setup(address, code, password string) (Session, error) {
	if wait := a.throttle.wait(address); wait > 0 {
		return Session{}, PausedError{wait}
	}
	right, err := a.SetupCode()
	if err != nil {
		return Session{}, err
	}
	if right == "" {
		return Session{}, ErrSetupDone
	}
	if subtle.ConstantTimeCompare([]byte(normalize(code)), []byte(normalize(right))) != 1 {
		a.throttle.fail(address)
		return Session{}, ErrWrongCode
	}
	if !acceptable(password) {
		return Session{}, ErrPassword
	}

	a.hashing.Lock()
	hash := hashPassword(password)
	a.hashing.Unlock()
	if err := a.store.CreateAccount(hash); errors.Is(err, store.ErrAccountExists) {
		return Session{}, ErrSetupDone
	} else if err != nil {
		return Session{}, err
	}
	if err := a.store.DeleteSetupCode(); err != nil {
		return Session{}, err
	}
	a.throttle.succeed(address)
	return a.newSession()
}

// Login checks the password and returns a new session. With
// two-factor login it fails with ErrCodeNeeded until there is a code as well.
func (a *Auth) Login(address, password, code string) (Session, error) {
	if err := a.checkPassword(address, password); err != nil {
		return Session{}, err
	}
	if err := a.checkCode(address, code); err != nil {
		return Session{}, err
	}
	a.throttle.succeed(address)
	return a.newSession()
}

// checkPassword counts failures. Callers end the count after their last check,
// so that a known password does not allow endless guesses of the code.
func (a *Auth) checkPassword(address, password string) error {
	a.hashing.Lock()
	defer a.hashing.Unlock()
	if wait := a.throttle.wait(address); wait > 0 {
		return PausedError{wait}
	}
	hash, err := a.store.PasswordHash()
	if err != nil {
		return err
	}
	correct := false
	if hash != "" && len(password) <= maxPasswordLength {
		if correct, err = verifyPassword(password, hash); err != nil {
			return err
		}
	}
	if !correct {
		a.throttle.fail(address)
		return ErrWrongPassword
	}
	return nil
}

func acceptable(password string) bool {
	return utf8.RuneCountInString(password) >= MinPasswordLength && len(password) <= maxPasswordLength
}

func (a *Auth) newSession() (Session, error) {
	session := Session{Token: newSecret(), Key: newSecret()}
	return session, a.store.CreateSession(fingerprint(session.Token), fingerprint(session.Key), time.Now().Add(SessionLifetime))
}

func newSecret() string {
	secret := make([]byte, 32)
	rand.Read(secret)
	return hex.EncodeToString(secret)
}

func (a *Auth) Valid(session Session) (bool, error) {
	if session.Token == "" || session.Key == "" {
		return false, nil
	}
	return a.store.SessionValid(fingerprint(session.Token), fingerprint(session.Key))
}

// Known tells whether the token belongs to a session. That is only enough for
// what is not secret, such as pictures.
func (a *Auth) Known(token string) (bool, error) {
	return a.store.SessionKnown(fingerprint(token))
}

func (a *Auth) Logout(token string) error {
	return a.store.DeleteSession(fingerprint(token))
}

// fingerprint is what the database stores, so a stolen copy holds no usable tokens.
func fingerprint(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// ChangePassword checks the current password and signs out every other browser.
func (a *Auth) ChangePassword(address, token, current, next string) error {
	if err := a.checkPassword(address, current); err != nil {
		return err
	}
	a.throttle.succeed(address)
	if !acceptable(next) {
		return ErrPassword
	}
	a.hashing.Lock()
	hash := hashPassword(next)
	a.hashing.Unlock()
	if err := a.store.ChangePassword(hash); err != nil {
		return err
	}
	return a.store.DeleteOtherSessions(fingerprint(token))
}
