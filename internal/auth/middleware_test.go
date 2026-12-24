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

const testIssuer = "https://auth.example.com"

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
	return signClaims(t, priv, jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":   testIssuer,
		"sub":   sub,
		"aud":   aud,
		"iat":   time.Now().Unix(),
		"exp":   exp.Unix(),
		"admin": true,
	})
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

			mw := auth.NewMiddleware(auth.NewStaticKeyProvider(keyPub), auth.NewDenylist(), testIssuer)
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

// validAccessClaims is what account-manager puts in an admin's access token
// for this app. Each case changes one thing from here.
func validAccessClaims() jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{
		"iss":   testIssuer,
		"aud":   "service-manager",
		"sub":   "user",
		"iat":   now.Add(-time.Minute).Unix(),
		"exp":   now.Add(time.Hour).Unix(),
		"admin": true,
	}
}

func signClaims(t *testing.T, priv *rsa.PrivateKey, method jwt.SigningMethod, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(priv)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}

func setClaim(key string, value any) func(jwt.MapClaims) {
	return func(c jwt.MapClaims) { c[key] = value }
}

func dropClaim(key string) func(jwt.MapClaims) {
	return func(c jwt.MapClaims) { delete(c, key) }
}

// mfaStepShape is the token account-manager issues after the password only.
func mfaStepShape(c jwt.MapClaims) {
	delete(c, "aud")
	delete(c, "admin")
	c["mfaPending"] = true
}

// logoutShape is account-manager's backchannel logout token.
func logoutShape(c jwt.MapClaims) {
	delete(c, "aud")
	delete(c, "admin")
	c["jti"] = "0123456789abcdef"
	c["events"] = map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}}
}

func TestMiddleware_AccessClaims(t *testing.T) {
	priv, pub := generateTestKeypair(t)

	const (
		ok     = http.StatusOK
		unauth = http.StatusUnauthorized
		forbid = http.StatusForbidden
	)
	cases := []struct {
		name      string
		mutate    func(jwt.MapClaims)
		method    jwt.SigningMethod // nil means RS256
		loggedOut bool              // the user logged out after the token's iat
		want      int
	}{
		{name: "valid admin token", want: ok},
		{name: "aud as array", mutate: setClaim("aud", []string{"service-manager"}), want: ok},
		{name: "mfaPending false", mutate: setClaim("mfaPending", false), want: ok},

		{name: "no admin", mutate: dropClaim("admin"), want: forbid},
		{name: "admin false", mutate: setClaim("admin", false), want: forbid},
		{name: "admin string true", mutate: setClaim("admin", "true"), want: forbid},
		{name: "admin number 1", mutate: setClaim("admin", 1), want: forbid},

		{name: "mfaPending true with valid iss, aud and admin", mutate: setClaim("mfaPending", true), want: unauth},
		{name: "mfaPending string false", mutate: setClaim("mfaPending", "false"), want: unauth},
		{name: "no aud", mutate: dropClaim("aud"), want: unauth},
		{name: "aud chore-chart", mutate: setClaim("aud", "chore-chart"), want: unauth},
		{name: "aud account-manager", mutate: setClaim("aud", "account-manager"), want: unauth},
		{name: "aud array of other apps", mutate: setClaim("aud", []string{"chore-chart", "account-manager"}), want: unauth},
		{name: "no iss", mutate: dropClaim("iss"), want: unauth},
		{name: "wrong iss", mutate: setClaim("iss", "https://evil.example.com"), want: unauth},
		{name: "iss with trailing slash", mutate: setClaim("iss", testIssuer+"/"), want: unauth},
		{name: "no exp", mutate: dropClaim("exp"), want: unauth},
		{name: "no sub", mutate: dropClaim("sub"), want: unauth},
		{name: "empty sub", mutate: setClaim("sub", ""), want: unauth},
		{name: "numeric sub", mutate: setClaim("sub", 42), want: unauth},
		{name: "RS512 signature", method: jwt.SigningMethodRS512, want: unauth},
		{name: "MFA step shape", mutate: mfaStepShape, want: unauth},
		{name: "logout shape", mutate: logoutShape, want: unauth},
		{name: "non-admin on denylist", mutate: dropClaim("admin"), loggedOut: true, want: unauth},
	}

	wantError := map[int]string{unauth: "unauthenticated", forbid: "forbidden"}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			claims := validAccessClaims()
			if tc.mutate != nil {
				tc.mutate(claims)
			}
			method := tc.method
			if method == nil {
				method = jwt.SigningMethodRS256
			}
			denylist := auth.NewDenylist()
			if tc.loggedOut {
				denylist.Add("user", time.Now())
			}

			var called bool
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				w.WriteHeader(http.StatusOK)
			})
			mw := auth.NewMiddleware(auth.NewStaticKeyProvider(pub), denylist, testIssuer)
			req := httptest.NewRequest(http.MethodGet, "/api/containers", nil)
			req.AddCookie(&http.Cookie{Name: "sm_token", Value: signClaims(t, priv, method, claims)})
			w := httptest.NewRecorder()
			mw(next).ServeHTTP(w, req)

			if w.Code != tc.want {
				t.Errorf("status %d, want %d", w.Code, tc.want)
			}
			if wantCalled := tc.want == ok; called != wantCalled {
				t.Errorf("next called=%v, want %v", called, wantCalled)
			}
			if tc.want == ok {
				return
			}
			if ct := w.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}
			var body map[string]string
			if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body["error"] != wantError[tc.want] {
				t.Errorf("error field: %q, want %q", body["error"], wantError[tc.want])
			}
		})
	}
}
