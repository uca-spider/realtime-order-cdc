// These tests live in package auth (not auth_test) on purpose: they replace
// the issuer's clock to test expiry without sleeping.
package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestHashPasswordThenVerify(t *testing.T) {
	const plain = "correct horse battery"

	hash, err := HashPassword(plain)
	require.NoError(t, err)
	require.NotEqual(t, plain, hash, "the plaintext must never be stored")

	require.NoError(t, VerifyPassword(hash, plain))
	require.ErrorIs(t, VerifyPassword(hash, "wrong password"), ErrPasswordMismatch)
}

func TestHashPasswordIsSalted(t *testing.T) {
	const plain = "correct horse battery"

	first, err := HashPassword(plain)
	require.NoError(t, err)
	second, err := HashPassword(plain)
	require.NoError(t, err)

	// Same input, different hash: bcrypt mixes in a random salt, which is what
	// makes precomputed rainbow tables useless against us.
	require.NotEqual(t, first, second)
	require.NoError(t, VerifyPassword(first, plain))
	require.NoError(t, VerifyPassword(second, plain))
}

func TestHashPasswordEnforcesLengthPolicy(t *testing.T) {
	_, err := HashPassword("short")
	require.ErrorIs(t, err, ErrPasswordTooShort)

	tooLong := make([]byte, MaxPasswordBytes+1)
	for i := range tooLong {
		tooLong[i] = 'a'
	}
	_, err = HashPassword(string(tooLong))
	require.ErrorIs(t, err, ErrPasswordTooLong)
}

func TestVerifyPasswordRejectsGarbageHash(t *testing.T) {
	err := VerifyPassword("not-a-bcrypt-hash", "correct horse battery")
	require.Error(t, err)
	// A corrupted stored hash is an internal problem, not a wrong password:
	// the handler must answer 500, not 401.
	require.NotErrorIs(t, err, ErrPasswordMismatch)
}

func TestNewTokenIssuerValidatesConfig(t *testing.T) {
	_, err := NewTokenIssuer("", time.Hour)
	require.Error(t, err)

	_, err = NewTokenIssuer("secret", 0)
	require.Error(t, err)
}

// newTestIssuer returns an issuer whose clock is frozen at base.
func newTestIssuer(t *testing.T, base time.Time) *TokenIssuer {
	t.Helper()
	ti, err := NewTokenIssuer("test-secret", time.Hour)
	require.NoError(t, err)
	ti.now = func() time.Time { return base }
	return ti
}

func TestIssueAndParseRoundTrip(t *testing.T) {
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	ti := newTestIssuer(t, base)

	token, expiresAt, err := ti.Issue(42, "admin")
	require.NoError(t, err)
	require.Equal(t, base.Add(time.Hour), expiresAt)

	claims, err := ti.Parse(token)
	require.NoError(t, err)
	require.Equal(t, "admin", claims.Role)
	require.Equal(t, tokenIssuer, claims.Issuer)

	userID, err := claims.UserID()
	require.NoError(t, err)
	require.Equal(t, int64(42), userID)
}

func TestParseRejectsExpiredToken(t *testing.T) {
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	ti := newTestIssuer(t, base)

	token, _, err := ti.Issue(42, "customer")
	require.NoError(t, err)

	// Move the clock past the 1h TTL.
	ti.now = func() time.Time { return base.Add(2 * time.Hour) }

	_, err = ti.Parse(token)
	require.ErrorIs(t, err, ErrInvalidToken)
}

func TestParseRejectsTokenSignedWithAnotherSecret(t *testing.T) {
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	ours := newTestIssuer(t, base)

	attacker, err := NewTokenIssuer("some-other-secret", time.Hour)
	require.NoError(t, err)
	attacker.now = func() time.Time { return base }

	forged, _, err := attacker.Issue(1, "admin")
	require.NoError(t, err)

	_, err = ours.Parse(forged)
	require.ErrorIs(t, err, ErrInvalidToken)
}

// This is the algorithm-confusion attack: a token with a valid-looking payload
// but no signature at all. jwt.WithValidMethods is what stops it.
func TestParseRejectsUnsignedToken(t *testing.T) {
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	ti := newTestIssuer(t, base)

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "1",
			Issuer:    tokenIssuer,
			IssuedAt:  jwt.NewNumericDate(base),
			ExpiresAt: jwt.NewNumericDate(base.Add(time.Hour)),
		},
		Role: "admin",
	}
	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).
		SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	_, err = ti.Parse(unsigned)
	require.ErrorIs(t, err, ErrInvalidToken)
}

func TestParseRejectsMalformedToken(t *testing.T) {
	ti := newTestIssuer(t, time.Now())

	_, err := ti.Parse("not.a.token")
	require.ErrorIs(t, err, ErrInvalidToken)
}
