package auth

import (
	"crypto/rand"
	"errors"
	"strings"
)

const recoveryCodes = 10

var (
	ErrCodeNeeded     = errors.New("enter the code from your authenticator app")
	ErrWrongTwoFactor = errors.New("wrong code")
	ErrNoTwoFactor    = errors.New("start the setup of two-factor login again")
	ErrTwoFactorOn    = errors.New("turn off two-factor login first")
)

// TwoFactor describes the state of two-factor login.
type TwoFactor struct {
	Enabled bool `json:"enabled"`
	// RecoveryCodes is how many of them are left.
	RecoveryCodes int `json:"recoveryCodes"`
}

func (a *Auth) TwoFactor() (TwoFactor, error) {
	secret, err := a.store.TOTPSecret()
	if err != nil || secret == "" {
		return TwoFactor{}, err
	}
	left, err := a.store.RecoveryCodes()
	return TwoFactor{Enabled: true, RecoveryCodes: left}, err
}

// PrepareTwoFactor returns a new secret and the address for its QR code. It
// takes effect once EnableTwoFactor gets a matching code.
func (a *Auth) PrepareTwoFactor() (secret, address string, err error) {
	a.pendingMu.Lock()
	defer a.pendingMu.Unlock()
	if err := a.needNoTwoFactor(); err != nil {
		return "", "", err
	}
	a.pending = newTOTPSecret()
	return a.pending, totpAddress(a.pending), nil
}

// needNoTwoFactor keeps the password alone from replacing the authenticator app.
func (a *Auth) needNoTwoFactor() error {
	secret, err := a.store.TOTPSecret()
	if err == nil && secret != "" {
		return ErrTwoFactorOn
	}
	return err
}

// EnableTwoFactor turns on the prepared secret, signs out every other browser
// and returns codes for the day the phone is lost.
func (a *Auth) EnableTwoFactor(address, token, password, code string) ([]string, error) {
	a.pendingMu.Lock()
	defer a.pendingMu.Unlock()
	if a.pending == "" {
		return nil, ErrNoTwoFactor
	}
	if err := a.needNoTwoFactor(); err != nil {
		return nil, err
	}
	if err := a.checkPassword(address, password); err != nil {
		return nil, err
	}
	step, found, err := matchTOTP(a.pending, normalize(code), a.now())
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrWrongTwoFactor
	}
	a.throttle.succeed(address)

	codes := make([]string, recoveryCodes)
	hashes := make([][]byte, recoveryCodes)
	for index := range codes {
		codes[index] = newGroupedCode()
		hashes[index] = fingerprint(normalize(codes[index]))
	}
	if err := a.store.EnableTwoFactor(a.pending, step, hashes); err != nil {
		return nil, err
	}
	a.pending = ""
	return codes, a.store.DeleteOtherSessions(fingerprint(token))
}

func (a *Auth) DisableTwoFactor(address, password, code string) error {
	if err := a.checkPassword(address, password); err != nil {
		return err
	}
	if err := a.checkCode(address, code); err != nil {
		return err
	}
	a.throttle.succeed(address)
	return a.store.DisableTwoFactor()
}

// checkCode accepts a code from the authenticator app or a recovery code, each
// of them only once. Without two-factor login it accepts everything.
func (a *Auth) checkCode(address, code string) error {
	secret, err := a.store.TOTPSecret()
	if err != nil || secret == "" {
		return err
	}
	code = normalize(code)
	if code == "" {
		return ErrCodeNeeded
	}
	if wait := a.throttle.wait(address); wait > 0 {
		return PausedError{wait}
	}
	step, found, err := matchTOTP(secret, code, a.now())
	if err != nil {
		return err
	}
	if found {
		found, err = a.store.UseTOTPStep(step)
	} else {
		found, err = a.store.UseRecoveryCode(fingerprint(code))
	}
	if err != nil {
		return err
	}
	if !found {
		a.throttle.fail(address)
		return ErrWrongTwoFactor
	}
	return nil
}

// normalize removes what people add when they copy or type a code.
func normalize(code string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "\t", "").Replace(strings.TrimSpace(code)))
}

// newGroupedCode returns a random code that is easy to type, such as ABCD-EFGH-JKLM.
func newGroupedCode() string {
	text := rand.Text()
	return text[:4] + "-" + text[4:8] + "-" + text[8:12]
}
