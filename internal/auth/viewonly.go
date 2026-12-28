package auth

// ViewOnly tells whether there is a password that only shows things.
func (a *Auth) ViewOnly() (bool, error) {
	hash, err := a.store.ViewPasswordHash()
	return hash != "", err
}

// SetViewPassword creates the view-only login or changes its password. The
// password of the owner protects against someone at an open browser.
func (a *Auth) SetViewPassword(address, own, password string) error {
	if err := a.checkPassword(address, own); err != nil {
		return err
	}
	a.throttle.succeed(address)
	if password == own {
		return ErrSamePassword
	}
	if !acceptable(password) {
		return ErrPassword
	}
	a.hashing.Lock()
	hash := hashPassword(password)
	a.hashing.Unlock()
	return a.store.SaveViewPassword(hash)
}

// RemoveViewPassword signs out everybody who used it.
func (a *Auth) RemoveViewPassword() error {
	return a.store.SaveViewPassword("")
}
