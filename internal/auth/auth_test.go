package auth

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	address  = "192.0.2.50"
	password = "correct horse battery"
)

func newAuth(t *testing.T) (*Auth, Session) {
	t.Helper()
	database, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	auth := New(database)
	started := time.Now()
	auth.now = func() time.Time { return started }
	session, err := auth.Setup(address, setupCode(t, auth), password)
	if err != nil {
		t.Fatal(err)
	}
	return auth, session
}

func setupCode(t *testing.T, auth *Auth) string {
	t.Helper()
	code, err := auth.SetupCode()
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func TestSetupCode(t *testing.T) {
	database, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	auth := New(database)
	first := setupCode(t, auth)
	if again := setupCode(t, New(database)); again != first || len(first) != len("ABCD-EFGH-JKLM") {
		t.Errorf("after a restart the code is %q instead of %q", again, first)
	}
	for _, code := range []string{"", "-", "ABCD-EFGH-JKLM"} {
		if _, err := auth.Setup(address, code, password); !errors.Is(err, ErrWrongCode) {
			t.Errorf("code %q: %v", code, err)
		}
	}
	typed := strings.ToLower(strings.ReplaceAll(first, "-", " "))
	if _, err := auth.Setup(address, typed, "too short"); !errors.Is(err, ErrPassword) {
		t.Errorf("short password: %v", err)
	}
	if _, err := auth.Setup(address, typed, password); err != nil {
		t.Errorf("typed without dashes: %v", err)
	}
	if _, err := auth.Setup(address, typed, password); !errors.Is(err, ErrSetupDone) {
		t.Errorf("second setup: %v", err)
	}
	if code := setupCode(t, auth); code != "" {
		t.Errorf("there is still a code: %q", code)
	}

	// Without the password there is another code, and nothing has to restart.
	if err := database.DeleteAccount(); err != nil {
		t.Fatal(err)
	}
	if next := setupCode(t, auth); next == "" || next == first {
		t.Errorf("after removing the password the code is %q", next)
	} else if _, err := auth.Setup(address, next, password); err != nil {
		t.Errorf("setup after removing the password: %v", err)
	}
}

// The values come from RFC 6238, shortened to six digits.
func TestTOTPCode(t *testing.T) {
	secret := secretEncoding.EncodeToString([]byte("12345678901234567890"))
	for seconds, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 20000000000: "353130"} {
		at := time.Unix(seconds, 0)
		if got, err := totpCode(secret, totpStep(at)); err != nil || got != want {
			t.Errorf("at %d: got %s, %v, want %s", seconds, got, err, want)
		}
		if _, found, _ := matchTOTP(secret, want, at.Add(totpPeriod*time.Second)); !found {
			t.Errorf("at %d: the previous code has to work", seconds)
		}
		if _, found, _ := matchTOTP(secret, want, at.Add(3*totpPeriod*time.Second)); found {
			t.Errorf("at %d: an old code must not work", seconds)
		}
	}
}

// Other apps on the same computer get the cookie from the browser, but no key.
func TestSessionNeedsKey(t *testing.T) {
	auth, session := newAuth(t)
	other, err := auth.Login(address, password, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, half := range []Session{{}, {Token: session.Token}, {Key: session.Key}, {Token: session.Token, Key: other.Key}, {Token: session.Token, Key: session.Token}} {
		if valid, err := auth.Access(half); valid != NoAccess || err != nil {
			t.Errorf("%+v is valid, %v", half, err)
		}
	}
	if valid, err := auth.Access(session); valid != FullAccess || err != nil {
		t.Errorf("the whole session: %d, %v", valid, err)
	}
	if known, _ := auth.Known(session.Token); !known {
		t.Error("the token is not known")
	}
	if err := auth.Logout(session.Token); err != nil {
		t.Fatal(err)
	}
	valid, _ := auth.Access(session)
	if known, _ := auth.Known(session.Token); valid != NoAccess || known {
		t.Error("the session is still there after signing out")
	}
}

func TestTwoFactor(t *testing.T) {
	auth, session := newAuth(t)
	other, err := auth.Login(address, password, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.EnableTwoFactor(address, session.Token, password, "123456"); !errors.Is(err, ErrNoTwoFactor) {
		t.Errorf("without preparation: %v", err)
	}
	secret, _, _ := auth.PrepareTwoFactor()
	// The previous step leaves the current one for signing in below.
	step := totpStep(auth.now())
	code := func(step int64) string {
		code, err := totpCode(secret, step)
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	if _, err := auth.EnableTwoFactor(address, session.Token, "wrong", code(step-1)); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password: %v", err)
	}
	if _, err := auth.EnableTwoFactor(address, session.Token, password, "000"); !errors.Is(err, ErrWrongTwoFactor) {
		t.Errorf("wrong code: %v", err)
	}
	recovery, err := auth.EnableTwoFactor(address, session.Token, password, code(step-1))
	if err != nil || len(recovery) != recoveryCodes {
		t.Fatalf("recovery codes = %v, %v", recovery, err)
	}
	if valid, _ := auth.Access(other); valid != NoAccess {
		t.Error("other browsers have to sign in again")
	}
	if valid, _ := auth.Access(session); valid != FullAccess {
		t.Error("this browser stays signed in")
	}

	if _, err := auth.Login(address, password, ""); !errors.Is(err, ErrCodeNeeded) {
		t.Errorf("without a code: %v", err)
	}
	if _, err := auth.Login(address, "wrong", code(step)); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password: %v", err)
	}
	spaced := code(step)[:3] + " " + code(step)[3:]
	if _, err := auth.Login(address, password, spaced); err != nil {
		t.Errorf("right code: %v", err)
	}
	if _, err := auth.Login(address, password, code(step)); !errors.Is(err, ErrWrongTwoFactor) {
		t.Errorf("a code works only once: %v", err)
	}
	if _, err := auth.Login(address, password, recovery[3]); err != nil {
		t.Errorf("recovery code: %v", err)
	}
	if _, err := auth.Login(address, password, recovery[3]); !errors.Is(err, ErrWrongTwoFactor) {
		t.Errorf("a recovery code works only once: %v", err)
	}
	if state, err := auth.TwoFactor(); err != nil || !state.Enabled || state.RecoveryCodes != recoveryCodes-1 {
		t.Errorf("state = %+v, %v", state, err)
	}

	// Otherwise the password would be enough to replace the authenticator app.
	if _, _, err := auth.PrepareTwoFactor(); !errors.Is(err, ErrTwoFactorOn) {
		t.Errorf("preparing it again: %v", err)
	}
	auth.pending = secret
	if _, err := auth.EnableTwoFactor(address, session.Token, password, code(step)); !errors.Is(err, ErrTwoFactorOn) {
		t.Errorf("turning it on again: %v", err)
	}
	if err := auth.DisableTwoFactor(address, password, ""); !errors.Is(err, ErrCodeNeeded) {
		t.Errorf("turning it off needs a code: %v", err)
	}
	if err := auth.DisableTwoFactor(address, password, recovery[0]); err != nil {
		t.Errorf("turning it off: %v", err)
	}
	if _, err := auth.Login(address, password, ""); err != nil {
		t.Errorf("after turning it off: %v", err)
	}
}

// A known password must not reset the count of wrong codes.
func TestCodeGuessingPauses(t *testing.T) {
	auth, session := newAuth(t)
	secret, _, _ := auth.PrepareTwoFactor()
	code, _ := totpCode(secret, totpStep(auth.now())-1)
	if _, err := auth.EnableTwoFactor(address, session.Token, password, code); err != nil {
		t.Fatal(err)
	}
	var paused PausedError
	for attempt := range freeAttempts + 1 {
		auth.Login(address, password, "")
		_, err := auth.Login(address, password, "not a code")
		if got := errors.As(err, &paused); got != (attempt == freeAttempts) {
			t.Fatalf("attempt %d: %v", attempt+1, err)
		}
	}
}

func TestResetRemovesTwoFactor(t *testing.T) {
	auth, session := newAuth(t)
	secret, _, _ := auth.PrepareTwoFactor()
	code, _ := totpCode(secret, totpStep(auth.now()))
	if _, err := auth.EnableTwoFactor(address, session.Token, password, code); err != nil {
		t.Fatal(err)
	}
	if err := auth.store.DeleteAccount(); err != nil {
		t.Fatal(err)
	}
	if state, err := auth.TwoFactor(); err != nil || state.Enabled {
		t.Errorf("state = %+v, %v", state, err)
	}
}

func TestThrottleCountsIPv6Networks(t *testing.T) {
	throttle := newThrottle()
	for attempt := range freeAttempts {
		throttle.fail(fmt.Sprintf("2001:db8:0:1::%d", attempt+1))
	}
	for address, paused := range map[string]bool{
		"2001:db8:0:1:ffff::9": true, "2001:db8:0:2::1": false, "192.0.2.1": false, "": false,
	} {
		if got := throttle.wait(address) > 0; got != paused {
			t.Errorf("%q paused = %v", address, got)
		}
	}
	throttle.succeed("2001:db8:0:1::77")
	if throttle.wait("2001:db8:0:1::1") > 0 {
		t.Error("signing in has to end the pause")
	}
}
