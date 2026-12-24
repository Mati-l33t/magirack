package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

// These are the values that every authenticator app understands (RFC 6238).
const (
	totpPeriod  = 30
	totpModulus = 1_000_000
	// totpDrift accepts the codes before and after the current one, because
	// the clock of a phone can be a little off.
	totpDrift        = 1
	totpSecretLength = 20
	issuer           = "MagiRack"
)

var secretEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func newTOTPSecret() string {
	secret := make([]byte, totpSecretLength)
	rand.Read(secret)
	return secretEncoding.EncodeToString(secret)
}

// totpAddress is what the QR code contains.
func totpAddress(secret string) string {
	values := url.Values{"secret": {secret}, "issuer": {issuer}}
	return "otpauth://totp/" + issuer + ":admin?" + values.Encode()
}

func totpStep(at time.Time) int64 {
	return at.Unix() / totpPeriod
}

func totpCode(secret string, step int64) (string, error) {
	key, err := secretEncoding.DecodeString(secret)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha1.New, key)
	binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0xf
	number := binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff
	return fmt.Sprintf("%06d", number%totpModulus), nil
}

// matchTOTP returns the time step that a code belongs to.
func matchTOTP(secret, code string, at time.Time) (step int64, found bool, err error) {
	current := totpStep(at)
	for candidate := current - totpDrift; candidate <= current+totpDrift; candidate++ {
		want, err := totpCode(secret, candidate)
		if err != nil {
			return 0, false, err
		}
		if subtle.ConstantTimeCompare([]byte(code), []byte(want)) == 1 {
			step, found = candidate, true
		}
	}
	return step, found, nil
}
