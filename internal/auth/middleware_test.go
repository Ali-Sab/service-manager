package auth_test

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"service-manager/internal/auth"
)

func generateTestKeypair(t *testing.T) (*rsa.PrivateKey, *rsa.PublicKey) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	return priv, &priv.PublicKey
}

func signTestToken(t *testing.T, priv *rsa.PrivateKey, sub, aud string, exp time.Time) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": sub,
		"aud": aud,
		"iat": time.Now().Unix(),
		"exp": exp.Unix(),
	})
	s, err := tok.SignedString(priv)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}

// signHS256Token produces a JWT signed with HMAC-SHA256 (wrong algorithm).
func signHS256Token(t *testing.T, secret []byte) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claims := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"user","exp":9999999999}`))
	msg := header + "." + claims
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(msg))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return msg + "." + sig
}

func TestMiddleware(t *testing.T) {
	priv, pub := generateTestKeypair(t)
	validToken := signTestToken(t, priv, "user", "service-manager", time.Now().Add(time.Hour))
	expiredToken := signTestToken(t, priv, "user", "service-manager", time.Now().Add(-time.Minute))
	_, otherPub := generateTestKeypair(t)
	wrongKeyToken := signTestToken(t, priv, "user", "service-manager", time.Now().Add(time.Hour))
	hs256Token := signHS256Token(t, []byte("secret"))

	cases := []struct {
		name       string
		cookieName string
		cookieVal  string
		keyPub     *rsa.PublicKey
		wantCalled bool
		wantStatus int
	}{
		{
			name:       "valid token allows request",
			cookieName: "sm_token",
			cookieVal:  validToken,
			keyPub:     pub,
			wantCalled: true,
			wantStatus: http.StatusOK,
		},
		{
			name:       "no cookie returns 401",
			wantCalled: false,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "empty cookie value returns 401",
			cookieName: "sm_token",
			cookieVal:  "",
			keyPub:     pub,
			wantCalled: false,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "expired token returns 401",
			cookieName: "sm_token",
			cookieVal:  expiredToken,
			keyPub:     pub,
			wantCalled: false,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "malformed token returns 401",
			cookieName: "sm_token",
			cookieVal:  "not.a.jwt",
			keyPub:     pub,
			wantCalled: false,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "wrong signing key returns 401",
			cookieName: "sm_token",
			cookieVal:  wrongKeyToken,
			keyPub:     otherPub,
			wantCalled: false,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "HS256 token rejected (algorithm confusion)",
			cookieName: "sm_token",
			cookieVal:  hs256Token,
			keyPub:     pub,
			wantCalled: false,
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			keyPub := tc.keyPub
			if keyPub == nil {
				keyPub = pub
			}
			var called bool
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				w.WriteHeader(http.StatusOK)
			})

			mw := auth.NewMiddleware(auth.NewStaticKeyProvider(keyPub), auth.NewDenylist())
			req := httptest.NewRequest(http.MethodGet, "/api/containers", nil)
			if tc.cookieName != "" {
				req.AddCookie(&http.Cookie{Name: tc.cookieName, Value: tc.cookieVal})
			}
			w := httptest.NewRecorder()
			mw(next).ServeHTTP(w, req)

			if called != tc.wantCalled {
				t.Errorf("next called=%v, want %v", called, tc.wantCalled)
			}
			if w.Code != tc.wantStatus {
				t.Errorf("status %d, want %d", w.Code, tc.wantStatus)
			}
			if tc.wantStatus == http.StatusUnauthorized {
				var body map[string]string
				if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
					t.Fatalf("decode 401 body: %v", err)
				}
				if body["error"] != "unauthenticated" {
					t.Errorf("error field: %q, want unauthenticated", body["error"])
				}
			}
		})
	}
}
