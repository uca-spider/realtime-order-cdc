// Package auth holds the authentication primitives of the service: password
// hashing and JSON Web Token issuing/parsing. It deliberately knows nothing
// about HTTP or about the database, so it can be unit tested on its own.
package auth

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

const (
	// MinPasswordBytes is our own policy, not a bcrypt limit.
	MinPasswordBytes = 8

	// MaxPasswordBytes is a hard limit of the bcrypt algorithm: it only looks
	// at the first 72 bytes of the input. Without this check a user could sign
	// up with a 100-byte password and later log in with just its first 72
	// bytes, which is surprising and looks like a security hole in an audit.
	MaxPasswordBytes = 72

	// passwordCost is the bcrypt work factor (2^cost iterations). Higher is
	// safer but slower; each +1 doubles the CPU cost of BOTH signup and login,
	// so it is also a denial-of-service knob. 10 (bcrypt.DefaultCost) is the
	// common production baseline: roughly 50-100ms per hash on a laptop.
	passwordCost = bcrypt.DefaultCost
)

var (
	ErrPasswordTooShort = fmt.Errorf("password must be at least %d bytes", MinPasswordBytes)
	ErrPasswordTooLong  = fmt.Errorf("password must be at most %d bytes", MaxPasswordBytes)

	// ErrPasswordMismatch is returned for a wrong password. Callers must NOT
	// leak the difference between "no such user" and "wrong password" to the
	// client: both become the same 401, otherwise the API becomes an email
	// enumeration oracle.
	ErrPasswordMismatch = errors.New("password does not match")
)

// HashPassword returns a bcrypt hash of plain. The returned string already
// embeds the algorithm, cost and a random per-password salt, so nothing else
// needs to be stored alongside it.
func HashPassword(plain string) (string, error) {
	if len(plain) < MinPasswordBytes {
		return "", ErrPasswordTooShort
	}
	if len(plain) > MaxPasswordBytes {
		return "", ErrPasswordTooLong
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(plain), passwordCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

// VerifyPassword reports whether plain matches the stored bcrypt hash.
// It returns ErrPasswordMismatch when it does not, and a wrapped error when
// the stored hash itself is unusable (corrupted or not a bcrypt hash).
func VerifyPassword(hash, plain string) error {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, bcrypt.ErrMismatchedHashAndPassword):
		return ErrPasswordMismatch
	default:
		return fmt.Errorf("compare password hash: %w", err)
	}
}
