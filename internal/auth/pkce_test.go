package auth_test

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"

	"service-manager/internal/auth"
)

func TestGenerateCodeVerifier(t *testing.T) {
	v1, err := auth.GenerateCodeVerifier()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	v2, _ := auth.GenerateCodeVerifier()

	if v1 == v2 {
		t.Error("two verifiers should not be equal")
	}
	if len(v1) < 43 {
		t.Errorf("verifier too short: %d chars", len(v1))
	}
	// base64.RawURLEncoding produces only [A-Za-z0-9-_]; all are RFC 7636 unreserved chars.
	for _, c := range v1 {
		if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_", c) {
			t.Errorf("illegal char in verifier: %q", c)
		}
	}
}

func TestGenerateCodeChallenge(t *testing.T) {
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	got := auth.GenerateCodeChallenge(verifier)

	h := sha256.Sum256([]byte(verifier))
	want := base64.RawURLEncoding.EncodeToString(h[:])

	if got != want {
		t.Errorf("challenge mismatch\n got:  %s\nwant: %s", got, want)
	}
}

func TestChallengeDiffersFromVerifier(t *testing.T) {
	v, _ := auth.GenerateCodeVerifier()
	c := auth.GenerateCodeChallenge(v)
	if v == c {
		t.Error("challenge must differ from verifier")
	}
}
