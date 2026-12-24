package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"service-manager/internal/api"
	"service-manager/internal/auth"
	"service-manager/internal/docker"
	"service-manager/internal/system"
)

const testIssuer = "https://auth.example.com"

// stubDocker and stubMetrics satisfy the interfaces with zero-value responses.
type stubDocker struct{}

func (stubDocker) ListContainers() ([]docker.ContainerSummary, error)          { return nil, nil }
func (stubDocker) GetContainerStats(string) (*docker.ContainerStats, error)    { return &docker.ContainerStats{}, nil }

type stubMetrics struct{}

func (stubMetrics) ReadMemInfo() (system.MemInfo, error) {
	return system.MemInfo{TotalKB: 1000, AvailableKB: 500, UsedKB: 500}, nil
}

func buildTestMux(t *testing.T) (http.Handler, *rsa.PrivateKey) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	store := api.NewSessionStore()
	t.Cleanup(store.Stop)
	cfg := api.OAuthConfig{
		ClientID:     "svc",
		AuthorizeURL: "http://account-manager/authorize",
		RedirectURI:  "http://localhost/oauth/callback",
		SessionStore: store,
	}
	return newMux(auth.NewStaticKeyProvider(&priv.PublicKey), testIssuer, cfg, "https://auth.example.com/logout", stubDocker{}, stubMetrics{}, ""), priv
}

func signToken(t *testing.T, priv *rsa.PrivateKey) string {
	t.Helper()
	return signMuxClaims(t, priv, adminClaims())
}

func adminClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"iss":   testIssuer,
		"aud":   "service-manager",
		"sub":   "user",
		"iat":   time.Now().Add(-time.Minute).Unix(),
		"exp":   time.Now().Add(time.Hour).Unix(),
		"admin": true,
	}
}

func signMuxClaims(t *testing.T, priv *rsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	s, err := tok.SignedString(priv)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}

func TestRouteProtection(t *testing.T) {
	mux, priv := buildTestMux(t)

	cases := []struct {
		name       string
		method     string
		path       string
		withToken  bool
		wantStatus int
	}{
		// Public routes — no token needed
		{"health check public", http.MethodGet, "/health", false, http.StatusOK},
		{"oauth start public", http.MethodGet, "/oauth/start", false, http.StatusFound},
		// Logout is public (cookie clear) but enforces POST
		{"logout GET is 405", http.MethodGet, "/api/auth/logout", false, http.StatusMethodNotAllowed},
		{"logout POST public", http.MethodPost, "/api/auth/logout", false, http.StatusNoContent},
		// Protected routes — no token → 401
		{"containers without token → 401", http.MethodGet, "/api/containers", false, http.StatusUnauthorized},
		{"system without token → 401", http.MethodGet, "/api/system", false, http.StatusUnauthorized},
		// Protected routes — with valid token → 200
		{"containers with token → 200", http.MethodGet, "/api/containers", true, http.StatusOK},
		{"system with token → 200", http.MethodGet, "/api/system", true, http.StatusOK},
		// Unknown route falls through to 404
		{"unknown route → 404", http.MethodGet, "/api/unknown", false, http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.withToken {
				req.AddCookie(&http.Cookie{Name: "sm_token", Value: signToken(t, priv)})
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, w.Code, tc.wantStatus)
			}
		})
	}
}

func TestRouteProtectionUnauthenticatedBodyIsJSON(t *testing.T) {
	mux, _ := buildTestMux(t)
	for _, path := range []string{"/api/containers", "/api/system"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		var body map[string]string
		if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
			t.Errorf("%s: 401 body is not valid JSON: %v", path, err)
		}
		if body["error"] != "unauthenticated" {
			t.Errorf("%s: error field = %q, want unauthenticated", path, body["error"])
		}
	}
}

func TestHealthEndpointBody(t *testing.T) {
	mux, _ := buildTestMux(t)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("health: status %d, want 200", w.Code)
	}
}

func TestProtectedRoutesMethodNotAllowed(t *testing.T) {
	mux, priv := buildTestMux(t)
	tok := signToken(t, priv)

	for _, path := range []string{"/api/containers", "/api/system"} {
		for _, method := range []string{http.MethodPost, http.MethodDelete, http.MethodPut} {
			req := httptest.NewRequest(method, path, nil)
			req.AddCookie(&http.Cookie{Name: "sm_token", Value: tok})
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s: got %d, want 405", method, path, w.Code)
			}
		}
	}
}

func TestUnauthenticatedResponseContentType(t *testing.T) {
	mux, _ := buildTestMux(t)
	for _, path := range []string{"/api/containers", "/api/system"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		ct := w.Header().Get("Content-Type")
		if !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s: Content-Type = %q, want application/json", path, ct)
		}
	}
}

// TestContainersIntegration wires the real mux to a fake Docker unix socket and
// verifies that an authenticated GET /api/containers returns the expected data.
func TestContainersIntegration(t *testing.T) {
	dir, err := os.MkdirTemp("", "dkr")
	if err != nil {
		t.Fatalf("mkdirtemp: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	sockPath := filepath.Join(dir, "d.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}

	fakeMux := http.NewServeMux()
	fakeMux.HandleFunc("/v1.47/containers/json", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]docker.ContainerSummary{ //nolint:errcheck
			{ID: "abc", Names: []string{"/nginx"}, State: "running", Status: "Up 1h", Image: "nginx:alpine"},
		})
	})
	fakeMux.HandleFunc("/v1.47/containers/abc/stats", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(docker.ContainerStats{ //nolint:errcheck
			MemoryStats: docker.MemoryStats{
				Usage: 20 * 1024 * 1024,
				Limit: 64 * 1024 * 1024,
				Stats: map[string]uint64{"cache": 4 * 1024 * 1024},
			},
		})
	})

	dockerSrv := &http.Server{Handler: fakeMux}
	go dockerSrv.Serve(ln) //nolint:errcheck
	t.Cleanup(func() { dockerSrv.Shutdown(context.Background()) }) //nolint:errcheck

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	store := api.NewSessionStore()
	t.Cleanup(store.Stop)
	cfg := api.OAuthConfig{
		ClientID:     "svc",
		AuthorizeURL: "http://account-manager/authorize",
		RedirectURI:  "http://localhost/oauth/callback",
		SessionStore: store,
	}

	dockerClient := docker.NewClient(sockPath)
	mux := newMux(auth.NewStaticKeyProvider(&priv.PublicKey), testIssuer, cfg, "https://auth.example.com/logout", dockerClient, stubMetrics{}, "")

	req := httptest.NewRequest(http.MethodGet, "/api/containers", nil)
	req.AddCookie(&http.Cookie{Name: "sm_token", Value: signToken(t, priv)})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", w.Code)
	}

	var result []api.ContainerInfo
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("got %d containers, want 1", len(result))
	}
	if result[0].Name != "nginx" {
		t.Errorf("Name: got %q, want nginx", result[0].Name)
	}
	wantRSS := uint64((20 - 4) * 1024 * 1024)
	if result[0].MemoryUsageBytes != wantRSS {
		t.Errorf("MemoryUsageBytes: got %d, want %d", result[0].MemoryUsageBytes, wantRSS)
	}
}

// TestSystemIntegration verifies the full GET /api/system path with a real
// metrics reader stub and a valid JWT.
func TestSystemIntegration(t *testing.T) {
	mux, priv := buildTestMux(t)

	req := httptest.NewRequest(http.MethodGet, "/api/system", nil)
	req.AddCookie(&http.Cookie{Name: "sm_token", Value: signToken(t, priv)})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", w.Code)
	}
	var result api.SystemInfo
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.MemTotalKB != 1000 {
		t.Errorf("MemTotalKB: got %d, want 1000", result.MemTotalKB)
	}
	if result.MemUsedPct == 0 {
		t.Error("MemUsedPct should not be zero")
	}
}

var protectedPaths = []string{"/api/system", "/api/containers", "/services/api/system", "/services/api/containers"}

func getWithToken(mux http.Handler, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(&http.Cookie{Name: "sm_token", Value: token})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w
}

func TestRouteProtectionNonAdmin(t *testing.T) {
	mux, priv := buildTestMux(t)
	claims := adminClaims()
	delete(claims, "admin")
	tok := signMuxClaims(t, priv, claims)

	for _, path := range protectedPaths {
		w := getWithToken(mux, path, tok)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: got %d, want 403", path, w.Code)
		}
		var body map[string]string
		if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
			t.Errorf("%s: body is not valid JSON: %v", path, err)
		} else if body["error"] != "forbidden" {
			t.Errorf("%s: error field = %q, want forbidden", path, body["error"])
		}
	}
}

// newMux must hand its issuer to the middleware.
func TestRouteProtectionWrongIssuer(t *testing.T) {
	mux, priv := buildTestMux(t)
	claims := adminClaims()
	claims["iss"] = "https://evil.example.com"
	tok := signMuxClaims(t, priv, claims)

	for _, path := range protectedPaths {
		if w := getWithToken(mux, path, tok); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401", path, w.Code)
		}
	}
}

// Logout tokens have no aud and no admin, so the access-token rules must not
// apply to the backchannel endpoint.
func TestBackchannelLogoutAcceptsLogoutToken(t *testing.T) {
	mux, priv := buildTestMux(t)
	access := signToken(t, priv)
	if w := getWithToken(mux, "/api/system", access); w.Code != http.StatusOK {
		t.Fatalf("before logout: got %d, want 200", w.Code)
	}

	logout := signMuxClaims(t, priv, jwt.MapClaims{
		"iss":    testIssuer,
		"sub":    "user",
		"iat":    time.Now().Unix(),
		"exp":    time.Now().Add(5 * time.Minute).Unix(),
		"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}},
	})
	form := url.Values{"logout_token": {logout}}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/backchannel-logout", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("backchannel logout: got %d, want 204", w.Code)
	}

	if w := getWithToken(mux, "/api/system", access); w.Code != http.StatusUnauthorized {
		t.Errorf("after logout: got %d, want 401", w.Code)
	}
}

// The process must refuse to start without JWT_ISSUER, before it asks
// account-manager for keys. The test binary re-runs itself as the server.
func TestMainRequiresJWTIssuer(t *testing.T) {
	if os.Getenv("SM_RUN_MAIN") == "1" {
		main()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestMainRequiresJWTIssuer$")
	cmd.Env = []string{
		"SM_RUN_MAIN=1",
		"ACCOUNT_MANAGER_URL=http://127.0.0.1:1", // nothing listens here
		"OAUTH_AUTHORIZE_URL=http://account-manager/authorize",
		"OAUTH_REDIRECT_URI=http://localhost/oauth/callback",
		"OAUTH_CLIENT_ID=svc",
		"OAUTH_CLIENT_SECRET=unused",
	}
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("main exited cleanly, want a fatal error; output:\n%s", out)
	}
	if want := "required env var JWT_ISSUER is not set"; !strings.Contains(string(out), want) {
		t.Errorf("output does not contain %q:\n%s", want, out)
	}
}
