// Package testutil holds helpers shared by tests in more than one package.
package testutil

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const Issuer = "https://auth.example.com"

// AdminClaims is what account-manager puts in an admin's access token for
// this app.
func AdminClaims() jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{
		"iss":   Issuer,
		"aud":   "service-manager",
		"sub":   "user",
		"iat":   now.Add(-time.Minute).Unix(),
		"exp":   now.Add(time.Hour).Unix(),
		"admin": true,
	}
}
