package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// tokenIssuer identifies who minted the token. It ends up in the "iss" claim
// and is verified on parse, so a token from another service of ours (a future
// admin tool, say) cannot be replayed against this API.
const tokenIssuer = "order-api"

// signingMethod is HMAC-SHA256: one shared secret, no key pair to manage.
// Parse() pins this method explicitly; see the comment there for why.
var signingMethod = jwt.SigningMethodHS256

// ErrInvalidToken covers every reason a token is not acceptable: bad
// signature, expired, wrong issuer, wrong algorithm, malformed. The HTTP layer
// turns all of them into a single 401 so an attacker learns nothing about
// which check failed.
var ErrInvalidToken = errors.New("invalid token")

// Claims is the token payload. RegisteredClaims gives us the standard fields
// (sub, iss, exp, iat); Role is our only custom claim.
//
// Role is embedded in the token so that authorization checks need no database
// round trip. The trade-off: if an admin is demoted, their existing token keeps
// admin rights until it expires. That is acceptable at JWT_TTL=24h for this
// project and is recorded in the auth ADR.
type Claims struct {
	jwt.RegisteredClaims
	Role string `json:"role"`
}

// UserID parses the "sub" claim back into our numeric user id. JWT requires
// "sub" to be a string, so the id is stored as a decimal string.
func (c *Claims) UserID() (int64, error) {
	id, err := strconv.ParseInt(c.Subject, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: subject %q is not a user id", ErrInvalidToken, c.Subject)
	}
	return id, nil
}

// TokenIssuer mints and verifies access tokens.
type TokenIssuer struct {
	secret []byte
	ttl    time.Duration

	// now is the clock. It exists so tests can move time forward instead of
	// sleeping; production always gets time.Now.
	now func() time.Time
}

// NewTokenIssuer validates the signing configuration up front, at startup,
// rather than letting a misconfiguration surface as a failed login later.
func NewTokenIssuer(secret string, ttl time.Duration) (*TokenIssuer, error) {
	if secret == "" {
		return nil, errors.New("jwt secret must not be empty")
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("jwt ttl must be positive, got %s", ttl)
	}
	return &TokenIssuer{secret: []byte(secret), ttl: ttl, now: time.Now}, nil
}

// Issue returns a signed token for the user plus the moment it expires (handy
// to return to the client as expires_at).
func (ti *TokenIssuer) Issue(userID int64, role string) (string, time.Time, error) {
	issuedAt := ti.now()
	expiresAt := issuedAt.Add(ti.ttl)

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			Issuer:    tokenIssuer,
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
		Role: role,
	}

	signed, err := jwt.NewWithClaims(signingMethod, claims).SignedString(ti.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign token: %w", err)
	}
	return signed, expiresAt, nil
}

// Parse verifies the signature and the standard claims, then returns the
// payload. Every failure is reported as ErrInvalidToken.
func (ti *TokenIssuer) Parse(raw string) (*Claims, error) {
	claims := &Claims{}

	_, err := jwt.ParseWithClaims(raw, claims,
		func(*jwt.Token) (any, error) { return ti.secret, nil },
		// Pinning the accepted algorithm is the single most important line
		// here. Without it, an attacker can hand us a token whose header says
		// alg=none (no signature at all) or alg=RS256 (so our HMAC secret gets
		// treated as an RSA public key) and the library would happily accept
		// it. This is the classic JWT algorithm-confusion attack.
		jwt.WithValidMethods([]string{signingMethod.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		// exp and iat must be present, not just valid if present.
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithTimeFunc(ti.now),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidToken, err)
	}
	return claims, nil
}
