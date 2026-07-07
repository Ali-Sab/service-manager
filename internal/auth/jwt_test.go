package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"service-manager/internal/auth"
)

func TestVerifyToken(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	pub := &priv.PublicKey

	otherPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("keygen other: %v", err)
	}

	sign := func(claims jwt.MapClaims) string {
		t.Helper()
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		s, err := tok.SignedString(priv)
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		return s
	}

	cases := []struct {
		name    string
		token   string
		wantErr bool
		wantSub string
	}{
		{
			name:    "valid RS256 token returns claims",
			token:   sign(jwt.MapClaims{"sub": "alice", "exp": time.Now().Add(time.Hour).Unix()}),
			wantSub: "alice",
		},
		{
			name:    "expired token is rejected",
			token:   sign(jwt.MapClaims{"sub": "alice", "exp": time.Now().Add(-time.Minute).Unix()}),
			wantErr: true,
		},
		{
			name:    "malformed token is rejected",
			token:   "not.a.token",
			wantErr: true,
		},
		{
			name:    "empty token is rejected",
			token:   "",
			wantErr: true,
		},
		{
			name: "token signed with wrong key is rejected",
			token: func() string {
				tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
					"sub": "alice",
					"exp": time.Now().Add(time.Hour).Unix(),
				})
				s, err := tok.SignedString(otherPriv)
				if err != nil {
					t.Fatalf("sign with other key: %v", err)
				}
				return s
			}(),
			wantErr: true,
		},
		{
			name:    "HS256 token rejected (algorithm confusion)",
			token:   signHS256Token(t, []byte("secret")),
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			claims, err := auth.VerifyToken(tc.token, pub)
			if tc.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if claims == nil {
				t.Error("expected non-nil claims")
			}
			if sub, _ := claims["sub"].(string); sub != tc.wantSub {
				t.Errorf("sub claim = %q, want %q", sub, tc.wantSub)
			}
		})
	}
}
