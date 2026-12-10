package auth

import (
	"context"
	"crypto/mldsa"
	"errors"
	"net"
	"net/netip"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jws"
	"github.com/lestrrat-go/jwx/v4/jwt"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/user"
)

type (
	accessTokenClaims struct {
		ExpiresAt  time.Time
		UserID     string
		SessionID  string
		Username   string
		AppVersion string
	}

	refreshTokenClaims struct {
		ID         string
		UserID     string
		SessionID  string
		AppVersion string
		Temporary  bool
	}
)

const (
	browserSessionSigningKeySize = 64
	accessTokenSubject           = "access"
	browserTokenSubject          = "browser_session"
	refreshTokenSubject          = "refresh"
	browserRefreshSubject        = "browser_refresh"
	claimSessionID               = "sid"
	claimUserID                  = "user_id"
	claimUsername                = "username"
	claimEmail                   = "email"
	claimDisplayName             = "display_name"
	claimAppVersion              = "app_version"
	claimTokenType               = "token_type"
	claimFederatedCredentialID   = "federated_credential_id"
	claimTemporary               = "temporary"
)

var tokenParseOptions = []jwt.ParseOption{
	jwt.WithStrictStringClaims(true),
	jwt.WithRequiredClaim(jwt.SubjectKey),
	jwt.WithRequiredClaim(jwt.JwtIDKey),
	jwt.WithRequiredClaim(jwt.IssuedAtKey),
	jwt.WithRequiredClaim(jwt.ExpirationKey),
	jwt.WithRequiredClaim(claimSessionID),
	jwt.WithRequiredClaim(claimUserID),
}

func classifyJWTParseError(err error) error {
	switch {
	case errors.Is(err, jwt.TokenExpiredError{}):
		return common.ErrExpiredToken
	case errors.Is(err, jwt.MissingRequiredClaimError{}), errors.Is(err, jwt.ClaimValidationError{}):
		return common.ErrTokenValidation
	default:
		return common.ErrInvalidToken
	}
}

func parseAccessToken(ctx context.Context, rawToken string, key *mldsa.PublicKey) (*accessTokenClaims, error) {
	token, err := jwt.ParseString(rawToken, append(tokenParseOptions, jwt.WithKey(jwa.MLDSA87(), key), jwt.WithContext(ctx))...)
	if err != nil {
		return nil, classifyJWTParseError(err)
	}

	subject, _ := token.Subject()
	id, _ := token.JwtID()
	userID, _ := jwt.Get[string](token, claimUserID)
	sessionID, _ := jwt.Get[string](token, claimSessionID)
	if subject != accessTokenSubject || userID == "" || sessionID == "" || id != userID {
		return nil, common.ErrTokenValidation
	}

	username, usernameErr := jwt.Get[string](token, claimUsername)
	appVersion, appVersionErr := jwt.Get[string](token, claimAppVersion)
	if errors.Is(usernameErr, jwt.ClaimTypeMismatchError{}) || errors.Is(appVersionErr, jwt.ClaimTypeMismatchError{}) {
		return nil, common.ErrTokenValidation
	}
	expiresAt, _ := token.Expiration()
	return new(accessTokenClaims{UserID: userID, SessionID: sessionID, Username: username, AppVersion: appVersion, ExpiresAt: expiresAt}), nil
}

func parseBrowserToken(ctx context.Context, rawToken string, key []byte) (*accessTokenClaims, error) {
	token, err := jwt.ParseString(rawToken, append(tokenParseOptions, jwt.WithKey(jwa.HS512(), key), jwt.WithContext(ctx))...)
	if err != nil {
		return nil, classifyJWTParseError(err)
	}

	subject, _ := token.Subject()
	id, _ := token.JwtID()
	userID, _ := jwt.Get[string](token, claimUserID)
	sessionID, _ := jwt.Get[string](token, claimSessionID)
	if subject != browserTokenSubject || id == "" || userID == "" || sessionID == "" {
		return nil, common.ErrTokenValidation
	}

	appVersion, appVersionErr := jwt.Get[string](token, claimAppVersion)
	if errors.Is(appVersionErr, jwt.ClaimTypeMismatchError{}) {
		return nil, common.ErrTokenValidation
	}
	expiresAt, _ := token.Expiration()
	return new(accessTokenClaims{UserID: userID, SessionID: sessionID, AppVersion: appVersion, ExpiresAt: expiresAt}), nil
}

func signedTokenAlgorithm(rawToken string) (string, bool) {
	message, err := jws.Parse([]byte(rawToken), jws.WithCompact())
	if err != nil {
		return "", false
	}
	signatures := message.Signatures()
	if len(signatures) != 1 || signatures[0].ProtectedHeaders() == nil {
		return "", false
	}
	algorithm, ok := signatures[0].ProtectedHeaders().Algorithm()
	if !ok {
		return "", false
	}
	return algorithm.String(), true
}

func parseRefreshToken(ctx context.Context, rawToken, wantSubject string, key jwt.ParseOption) (*refreshTokenClaims, error) {
	token, err := jwt.ParseString(rawToken, append(tokenParseOptions, key, jwt.WithContext(ctx))...)
	if err != nil {
		claimErr := errors.Is(err, jwt.MissingRequiredClaimError{}) || errors.Is(err, jwt.ClaimValidationError{})
		return nil, kit.Ternary[error](claimErr, common.ErrTokenValidation, common.ErrInvalidToken)
	}

	subject, _ := token.Subject()
	id, _ := token.JwtID()
	userID, _ := jwt.Get[string](token, claimUserID)
	sessionID, _ := jwt.Get[string](token, claimSessionID)
	if subject != wantSubject || id == "" || userID == "" || sessionID == "" {
		return nil, common.ErrTokenValidation
	}

	appVersion, appVersionErr := jwt.Get[string](token, claimAppVersion)
	if errors.Is(appVersionErr, jwt.ClaimTypeMismatchError{}) {
		return nil, common.ErrTokenValidation
	}
	temporary, temporaryErr := jwt.Get[bool](token, claimTemporary)
	if errors.Is(temporaryErr, jwt.ClaimTypeMismatchError{}) {
		return nil, common.ErrTokenValidation
	}
	return new(refreshTokenClaims{ID: id, UserID: userID, SessionID: sessionID, AppVersion: appVersion, Temporary: temporary}), nil
}

func requireUser(ctx context.Context) (*user.User, error) {
	currentUser, exists := user.CurrentUserFromContext(ctx)
	if !exists || currentUser == nil {
		return nil, huma.Error401Unauthorized("Not authenticated")
	}
	return currentUser, nil
}

// setupFromLocalNetwork reports whether a setup request comes straight from the local network. A request relayed
// by a proxy is not: the proxy's own address would look local whatever the visitor's is.
func setupFromLocalNetwork(ip string, forwarding Forwarding) bool {
	relayed := forwarding.ForwardedFor != "" || forwarding.Forwarded != "" || forwarding.RealIP != ""
	return !relayed && isLocalNetworkAddress(ip)
}

// isLocalNetworkAddress reports whether ip is loopback, private (RFC 1918 or ULA), link-local,
// or in 100.64.0.0/10, the shared range VPNs such as Tailscale use.
func isLocalNetworkAddress(ip string) bool {
	host := ip
	if splitHost, _, splitErr := net.SplitHostPort(ip); splitErr == nil {
		host = splitHost
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	return addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || netip.MustParsePrefix("100.64.0.0/10").Contains(addr)
}
