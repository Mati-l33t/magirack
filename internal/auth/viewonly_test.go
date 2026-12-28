package auth

import (
	"errors"
	"testing"
)

const viewPassword = "just looking around"

func (a *Auth) expectAccess(t *testing.T, session Session, want Access) {
	t.Helper()
	if access, err := a.Access(session); access != want || err != nil {
		t.Errorf("access = %d, want %d (%v)", access, want, err)
	}
}

func TestViewOnlyLogin(t *testing.T) {
	auth, owner := newAuth(t)
	if _, err := auth.Login(address, viewPassword, ""); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("signed in before there was a view-only login: %v", err)
	}
	for _, attempt := range []struct {
		own, password string
		want          error
	}{
		{"not the password", viewPassword, ErrWrongPassword},
		{password, "short", ErrPassword},
		{password, password, ErrSamePassword},
		{password, viewPassword, nil},
		{viewPassword, "another password", ErrWrongPassword},
	} {
		if err := auth.SetViewPassword(address, attempt.own, attempt.password); !errors.Is(err, attempt.want) {
			t.Errorf("%+v: %v", attempt, err)
		}
	}

	viewer, err := auth.Login(address, viewPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	auth.expectAccess(t, viewer, ViewAccess)
	auth.expectAccess(t, owner, FullAccess)
	auth.expectAccess(t, Session{Token: viewer.Token, Key: owner.Key}, NoAccess)

	// Whoever knows the view-only password must not become the owner with it.
	if err := auth.ChangePassword(address, owner.Token, viewPassword, "a third password"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("the view-only password changed the other one: %v", err)
	}
	if err := auth.ChangePassword(address, owner.Token, password, viewPassword); !errors.Is(err, ErrSamePassword) {
		t.Errorf("both passwords are the same now: %v", err)
	}

	// A new password signs out everybody who had the old one, but not the owner.
	if err := auth.SetViewPassword(address, password, "another way to look"); err != nil {
		t.Fatal(err)
	}
	auth.expectAccess(t, viewer, NoAccess)
	auth.expectAccess(t, owner, FullAccess)
	if viewer, err = auth.Login(address, "another way to look", ""); err != nil {
		t.Fatal(err)
	}
	if err := auth.RemoveViewPassword(); err != nil {
		t.Fatal(err)
	}
	auth.expectAccess(t, viewer, NoAccess)
	if _, err := auth.Login(address, "another way to look", ""); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("the removed login still works: %v", err)
	}
}

func TestViewOnlyLoginEndsWithTheAccount(t *testing.T) {
	auth, _ := newAuth(t)
	if err := auth.SetViewPassword(address, password, viewPassword); err != nil {
		t.Fatal(err)
	}
	if err := auth.store.DeleteAccount(); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Login(address, viewPassword, ""); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("the view-only login outlived the account: %v", err)
	}
}

// Signing in to look must not give new attempts at the password of the owner.
func TestViewOnlyLoginKeepsThePause(t *testing.T) {
	auth, _ := newAuth(t)
	if err := auth.SetViewPassword(address, password, viewPassword); err != nil {
		t.Fatal(err)
	}
	for range freeAttempts - 1 {
		auth.Login(address, "a wrong password", "")
	}
	if _, err := auth.Login(address, viewPassword, ""); err != nil {
		t.Fatal(err)
	}
	auth.Login(address, "a wrong password", "")
	var paused PausedError
	if _, err := auth.Login(address, password, ""); !errors.As(err, &paused) {
		t.Errorf("no pause: %v", err)
	}
}
