package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"service-manager/internal/api"
)

// --- OAuthStartHandler ---

func TestOAuthStartHandler(t *testing.T) {
	cases := []struct {
		name     string
		query    string
		wantTo   string // substring the stored ReturnTo should match; empty means default
		checkURL func(t *testing.T, q url.Values)
	}{
		{
			name:  "redirects with PKCE params",
			query: "",
			checkURL: func(t *testing.T, q url.Values) {
				if q.Get("response_type") != "code" {
					t.Errorf("response_type: %q", q.Get("response_type"))
				}
				if q.Get("client_id") != "service-manager" {
					t.Errorf("client_id: %q", q.Get("client_id"))
				}
				if q.Get("code_challenge_method") != "S256" {
					t.Errorf("code_challenge_method: %q", q.Get("code_challenge_method"))
				}
				if q.Get("code_challenge") == "" {
					t.Error("missing code_challenge")
				}
				if q.Get("state") == "" {
					t.Error("missing state")
				}
			},
		},
		{
			name:   "safe return_to is preserved",
			query:  "?return_to=/services/custom/",
			wantTo: "/services/custom/",
		},
		{
			name:   "external return_to is rejected — falls back to default",
			query:  "?return_to=https://evil.com/steal",
			wantTo: "/services/",
		},
		{
			name:   "relative return_to without leading slash is rejected",
			query:  "?return_to=evil",
			wantTo: "/services/",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := api.NewSessionStore()
			defer store.Stop()
			cfg := api.OAuthConfig{
				ClientID:     "service-manager",
				AuthorizeURL: "http://account-manager:3001/authorize",
				RedirectURI:  "https://pi.ts.net/services/oauth/callback",
				SessionStore: store,
			}
			h := api.NewOAuthStartHandler(cfg)

			req := httptest.NewRequest(http.MethodGet, "/oauth/start"+tc.query, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			if w.Code != http.StatusFound {
				t.Fatalf("status %d, want 302", w.Code)
			}

			loc := w.Header().Get("Location")
			u, err := url.Parse(loc)
			if err != nil {
				t.Fatalf("invalid Location: %v", err)
			}

			if tc.checkURL != nil {
				tc.checkURL(t, u.Query())
			}

			if tc.wantTo != "" {
				state := u.Query().Get("state")
				sess, ok := store.Take(state)
				if !ok {
					t.Fatalf("no session found for state %q", state)
				}
				if sess.ReturnTo != tc.wantTo {
					t.Errorf("ReturnTo: got %q, want %q", sess.ReturnTo, tc.wantTo)
				}
			}
		})
	}
}

func TestOAuthStartHandlerDifferentStatesEachRequest(t *testing.T) {
	store := api.NewSessionStore()
	defer store.Stop()
	cfg := api.OAuthConfig{
		ClientID:     "service-manager",
		AuthorizeURL: "http://account-manager:3001/authorize",
		RedirectURI:  "https://pi.ts.net/services/oauth/callback",
		SessionStore: store,
	}
	h := api.NewOAuthStartHandler(cfg)

	do := func() url.Values {
		req := httptest.NewRequest(http.MethodGet, "/oauth/start", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		u, _ := url.Parse(w.Header().Get("Location"))
		return u.Query()
	}

	q1, q2 := do(), do()
	if q1.Get("state") == q2.Get("state") {
		t.Error("two requests should produce different state values")
	}
	if q1.Get("code_challenge") == q2.Get("code_challenge") {
		t.Error("two requests should produce different code_challenge values")
	}
}

// --- OAuthCallbackHandler ---

func TestOAuthCallbackHandler(t *testing.T) {
	cases := []struct {
		name       string
		query      string
		setupStore func(store *api.SessionStore)
		serverCode int
		wantStatus int
		wantCookie bool // expect sm_token cookie to be set
		wantRedirectTo string
	}{
		{
			name:  "success — sets sm_token cookie",
			query: "?code=authcode&state=test-state",
			setupStore: func(store *api.SessionStore) {
				store.Put("test-state", api.OAuthSession{
					Verifier: "test-verifier",
					ReturnTo: "/services/",
					At:       time.Now(),
				})
			},
			serverCode: http.StatusOK,
			wantStatus: http.StatusFound,
			wantCookie: true,
		},
		{
			name:       "missing state returns 400",
			query:      "?code=x",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "missing code returns 400",
			query:      "?state=x",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "unknown state returns 400",
			query:      "?code=x&state=unknown-state",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:           "access_denied error redirects home",
			query:          "?error=access_denied",
			wantStatus:     http.StatusFound,
			wantRedirectTo: "/services/",
		},
		{
			name:  "token endpoint error redirects to oauth/start",
			query: "?code=authcode&state=test-state",
			setupStore: func(store *api.SessionStore) {
				store.Put("test-state", api.OAuthSession{
					Verifier: "verifier",
					ReturnTo: "/services/",
					At:       time.Now(),
				})
			},
			serverCode:     http.StatusInternalServerError,
			wantStatus:     http.StatusFound,
			wantRedirectTo: "/services/oauth/start",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var fakeAM *httptest.Server
			if tc.serverCode != 0 {
				fakeAM = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if tc.serverCode != http.StatusOK {
						http.Error(w, "server error", tc.serverCode)
						return
					}
					json.NewEncoder(w).Encode(map[string]interface{}{
						"access_token":  "fake.jwt.token",
						"token_type":    "bearer",
						"expires_in":    3600,
						"refresh_token": "fake-refresh",
					})
				}))
				defer fakeAM.Close()
			}

			store := api.NewSessionStore()
			defer store.Stop()
			if tc.setupStore != nil {
				tc.setupStore(store)
			}

			cfg := api.OAuthConfig{
				ClientID:     "service-manager",
				ClientSecret: "secret",
				RedirectURI:  "https://pi.ts.net/services/oauth/callback",
				SessionStore: store,
			}
			if fakeAM != nil {
				cfg.TokenURL = fakeAM.URL + "/token"
			}

			h := api.NewOAuthCallbackHandler(cfg)
			req := httptest.NewRequest(http.MethodGet, "/oauth/callback"+tc.query, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Fatalf("status %d, want %d", w.Code, tc.wantStatus)
			}
			if tc.wantCookie {
				var hasToken bool
				for _, c := range w.Result().Cookies() {
					if c.Name == "sm_token" && c.HttpOnly && c.Value != "" {
						hasToken = true
					}
				}
				if !hasToken {
					t.Error("expected sm_token httpOnly cookie to be set")
				}
			}
			if tc.wantRedirectTo != "" {
				loc := w.Header().Get("Location")
				if !strings.Contains(loc, tc.wantRedirectTo) {
					t.Errorf("Location: got %q, want to contain %q", loc, tc.wantRedirectTo)
				}
			}
		})
	}
}

// --- SessionStore ---

func TestSessionStore(t *testing.T) {
	t.Run("Take is single-use", func(t *testing.T) {
		store := api.NewSessionStore()
		defer store.Stop()
		store.Put("key", api.OAuthSession{Verifier: "v", At: time.Now()})

		_, ok1 := store.Take("key")
		_, ok2 := store.Take("key")
		if !ok1 {
			t.Error("first Take should succeed")
		}
		if ok2 {
			t.Error("second Take on same key should return ok=false")
		}
	})

	t.Run("expired sessions are reaped", func(t *testing.T) {
		store := api.NewSessionStore()
		defer store.Stop()
		// Insert a session timestamped 11 minutes in the past.
		store.Put("old", api.OAuthSession{Verifier: "v", At: time.Now().Add(-11 * time.Minute)})
		store.Put("fresh", api.OAuthSession{Verifier: "v", At: time.Now()})

		store.ReapOnce()

		if _, ok := store.Take("old"); ok {
			t.Error("expired session should have been reaped")
		}
		if _, ok := store.Take("fresh"); !ok {
			t.Error("fresh session should survive reap")
		}
	})
}

// --- LogoutHandler ---

func TestLogoutHandler(t *testing.T) {
	const testLogoutURL = "https://auth.example.com/logout?post_logout_redirect_uri=https%3A%2F%2Fsm.example.com%2Fservices%2Foauth%2Fstart"

	cases := []struct {
		name       string
		method     string
		wantStatus int
	}{
		{
			name:       "POST clears cookies and returns X-Logout-URL",
			method:     http.MethodPost,
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "GET returns 405",
			method:     http.MethodGet,
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "DELETE returns 405",
			method:     http.MethodDelete,
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "PUT returns 405",
			method:     http.MethodPut,
			wantStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := api.NewLogoutHandler(testLogoutURL)
			req := httptest.NewRequest(tc.method, "/api/auth/logout", nil)
			req.AddCookie(&http.Cookie{Name: "sm_token", Value: "tok"})
			req.AddCookie(&http.Cookie{Name: "sm_refresh", Value: "ref"})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Errorf("status %d, want %d", w.Code, tc.wantStatus)
			}
			if tc.wantStatus == http.StatusNoContent {
				for _, c := range w.Result().Cookies() {
					if (c.Name == "sm_token" || c.Name == "sm_refresh") && c.MaxAge != -1 {
						t.Errorf("cookie %q not cleared (MaxAge=%d)", c.Name, c.MaxAge)
					}
				}
				if got := w.Header().Get("X-Logout-URL"); got != testLogoutURL {
					t.Errorf("X-Logout-URL = %q, want %q", got, testLogoutURL)
				}
			}
		})
	}
}

func TestLogoutHandlerCookieSecurityAttributes(t *testing.T) {
	h := api.NewLogoutHandler("https://auth.example.com/logout")
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	cookies := w.Result().Cookies()
	names := map[string]*http.Cookie{}
	for _, c := range cookies {
		names[c.Name] = c
	}

	for _, name := range []string{"sm_token", "sm_refresh"} {
		c, ok := names[name]
		if !ok {
			t.Errorf("cookie %q not set in response", name)
			continue
		}
		if !c.HttpOnly {
			t.Errorf("%s: want HttpOnly", name)
		}
		if !c.Secure {
			t.Errorf("%s: want Secure", name)
		}
		if c.SameSite != http.SameSiteStrictMode {
			t.Errorf("%s: want SameSite=Strict", name)
		}
		if c.MaxAge != -1 {
			t.Errorf("%s: MaxAge = %d, want -1", name, c.MaxAge)
		}
		if c.Value != "" {
			t.Errorf("%s: Value = %q, want empty", name, c.Value)
		}
	}
}

// --- OAuthCallback cookie attributes ---

func TestOAuthCallbackCookieAttributes(t *testing.T) {
	fakeAM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{ //nolint:errcheck
			"access_token":  "fake.jwt.token",
			"token_type":    "bearer",
			"expires_in":    3600,
			"refresh_token": "fake-refresh",
		})
	}))
	defer fakeAM.Close()

	store := api.NewSessionStore()
	defer store.Stop()
	store.Put("s1", api.OAuthSession{Verifier: "v", ReturnTo: "/services/", At: time.Now()})

	cfg := api.OAuthConfig{
		ClientID:     "svc",
		ClientSecret: "secret",
		RedirectURI:  "https://pi.ts.net/services/oauth/callback",
		TokenURL:     fakeAM.URL + "/token",
		SessionStore: store,
	}
	h := api.NewOAuthCallbackHandler(cfg)
	req := httptest.NewRequest(http.MethodGet, "/oauth/callback?code=abc&state=s1", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Fatalf("status %d, want 302", w.Code)
	}

	byName := map[string]*http.Cookie{}
	for _, c := range w.Result().Cookies() {
		byName[c.Name] = c
	}

	tok, ok := byName["sm_token"]
	if !ok {
		t.Fatal("sm_token cookie not set")
	}
	if !tok.HttpOnly {
		t.Error("sm_token: want HttpOnly")
	}
	if !tok.Secure {
		t.Error("sm_token: want Secure")
	}
	if tok.SameSite != http.SameSiteStrictMode {
		t.Error("sm_token: want SameSite=Strict")
	}
	if tok.MaxAge != 3600 {
		t.Errorf("sm_token MaxAge: got %d, want 3600", tok.MaxAge)
	}

	ref, ok := byName["sm_refresh"]
	if !ok {
		t.Fatal("sm_refresh cookie not set")
	}
	if !ref.HttpOnly {
		t.Error("sm_refresh: want HttpOnly")
	}
	if !ref.Secure {
		t.Error("sm_refresh: want Secure")
	}
	if ref.MaxAge != 30*24*60*60 {
		t.Errorf("sm_refresh MaxAge: got %d, want %d", ref.MaxAge, 30*24*60*60)
	}
}

func TestOAuthCallbackRedirectsToReturnTo(t *testing.T) {
	fakeAM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{ //nolint:errcheck
			"access_token": "tok",
			"expires_in":   900,
		})
	}))
	defer fakeAM.Close()

	cases := []struct {
		name     string
		returnTo string
		wantLoc  string
	}{
		{"valid return_to is used", "/services/custom/", "/services/custom/"},
		{"empty return_to falls back to default", "", "/services/"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := api.NewSessionStore()
			defer store.Stop()
			store.Put("state", api.OAuthSession{
				Verifier: "v",
				ReturnTo: tc.returnTo,
				At:       time.Now(),
			})
			cfg := api.OAuthConfig{
				ClientID:     "svc",
				ClientSecret: "secret",
				TokenURL:     fakeAM.URL + "/token",
				SessionStore: store,
			}
			h := api.NewOAuthCallbackHandler(cfg)
			req := httptest.NewRequest(http.MethodGet, "/oauth/callback?code=x&state=state", nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			loc := w.Header().Get("Location")
			if !strings.Contains(loc, tc.wantLoc) {
				t.Errorf("Location = %q, want to contain %q", loc, tc.wantLoc)
			}
		})
	}
}

func TestOAuthCallbackNoRefreshCookieWhenTokenMissing(t *testing.T) {
	fakeAM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{ //nolint:errcheck
			"access_token": "tok",
			"expires_in":   900,
			// no refresh_token field
		})
	}))
	defer fakeAM.Close()

	store := api.NewSessionStore()
	defer store.Stop()
	store.Put("s2", api.OAuthSession{Verifier: "v", ReturnTo: "/services/", At: time.Now()})

	cfg := api.OAuthConfig{
		ClientID: "svc", ClientSecret: "s", TokenURL: fakeAM.URL + "/token", SessionStore: store,
	}
	h := api.NewOAuthCallbackHandler(cfg)
	req := httptest.NewRequest(http.MethodGet, "/oauth/callback?code=abc&state=s2", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	for _, c := range w.Result().Cookies() {
		if c.Name == "sm_refresh" {
			t.Error("sm_refresh should not be set when token response has no refresh_token")
		}
	}
}

// --- DiscoverLogoutURL ---

func TestDiscoverLogoutURL(t *testing.T) {
	cases := []struct {
		name         string
		handler      http.HandlerFunc
		authorizeURL string
		wantURL      string
	}{
		{
			name: "uses end_session_endpoint from discovery doc",
			handler: func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(map[string]string{ //nolint:errcheck
					"end_session_endpoint": "http://internal-host/end-session",
				})
			},
			authorizeURL: "https://public.example.com/authorize",
			wantURL:      "https://public.example.com/end-session",
		},
		{
			name:         "unreachable server returns fallback",
			handler:      nil,
			authorizeURL: "https://public.example.com/authorize",
			wantURL:      "https://public.example.com/logout",
		},
		{
			name:         "404 response returns fallback",
			handler:      http.NotFound,
			authorizeURL: "https://public.example.com/authorize",
			wantURL:      "https://public.example.com/logout",
		},
		{
			name: "empty end_session_endpoint returns fallback",
			handler: func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(map[string]string{}) //nolint:errcheck
			},
			authorizeURL: "https://public.example.com/authorize",
			wantURL:      "https://public.example.com/logout",
		},
		{
			name: "malformed JSON returns fallback",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte("not json")) //nolint:errcheck
			},
			authorizeURL: "https://public.example.com/authorize",
			wantURL:      "https://public.example.com/logout",
		},
		{
			name: "rebases internal hostname path onto public origin",
			handler: func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(map[string]string{ //nolint:errcheck
					"end_session_endpoint": "http://internal:3001/oauth/end-session?foo=bar",
				})
			},
			authorizeURL: "https://public.example.com/authorize",
			wantURL:      "https://public.example.com/oauth/end-session?foo=bar",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var accountManagerURL string
			if tc.handler != nil {
				srv := httptest.NewServer(tc.handler)
				defer srv.Close()
				accountManagerURL = srv.URL
			} else {
				accountManagerURL = "http://127.0.0.1:19998"
			}

			got := api.DiscoverLogoutURL(accountManagerURL, tc.authorizeURL)
			if got != tc.wantURL {
				t.Errorf("DiscoverLogoutURL = %q, want %q", got, tc.wantURL)
			}
		})
	}
}
