package auth

import (
	"crypto/rsa"
	"fmt"

	"github.com/golang-jwt/jwt/v5"
)

// VerifyToken validates an RS256 JWT and returns its claims.
func VerifyToken(tokenStr string, pub *rsa.PublicKey) (jwt.MapClaims, error) {
	tok, err := jwt.ParseWithClaims(tokenStr, jwt.MapClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return pub, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok || !tok.Valid {
		return nil, fmt.Errorf("invalid token")
	}
	return claims, nil
}

// accessAudience is the aud account-manager puts in this app's access tokens.
const accessAudience = "service-manager"

// VerifyAccessToken validates the access token of a signed-in request.
// VerifyToken is looser because backchannel logout tokens use it.
// It does not check admin; the middleware does.
func VerifyAccessToken(tokenStr string, pub *rsa.PublicKey, issuer string) (jwt.MapClaims, error) {
	// WithIssuer("") would skip the check.
	if issuer == "" {
		return nil, fmt.Errorf("issuer is not configured")
	}
	claims := jwt.MapClaims{}
	if _, err := jwt.ParseWithClaims(tokenStr, claims,
		func(*jwt.Token) (any, error) { return pub, nil },
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithIssuer(issuer),
		jwt.WithAudience(accessAudience),
		jwt.WithExpirationRequired(),
	); err != nil {
		return nil, err
	}
	if sub, _ := claims["sub"].(string); sub == "" {
		return nil, fmt.Errorf("missing sub")
	}
	// account-manager adds mfaPending only to the password-only step token.
	// Any value except the boolean false, including the string "false", means
	// MFA is not complete.
	if v, ok := claims["mfaPending"]; ok && v != false {
		return nil, fmt.Errorf("MFA is not complete")
	}
	return claims, nil
}
