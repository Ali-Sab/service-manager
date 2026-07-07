package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"service-manager/internal/auth"
)

var tokenClient = &http.Client{Timeout: 15 * time.Second}

// isSafeReturnTo returns true only for same-origin relative paths.
func isSafeReturnTo(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "" && u.Host == "" && strings.HasPrefix(s, "/")
}

// OAuthSession holds temporary PKCE state between /oauth/start and /oauth/callback.
type OAuthSession struct {
	Verifier string
	ReturnTo string
	At       time.Time
}

// SessionStore is a thread-safe, in-memory store for OAuth sessions keyed by state.
type SessionStore struct {
	mu     sync.Mutex
	m      map[string]OAuthSession
	stopCh chan struct{}
}

func NewSessionStore() *SessionStore {
	s := &SessionStore{m: make(map[string]OAuthSession), stopCh: make(chan struct{})}
	go s.reapLoop()
	return s
}

// Stop halts the background reap goroutine. Call when the store is no longer needed.
func (s *SessionStore) Stop() { close(s.stopCh) }

func (s *SessionStore) Put(state string, sess OAuthSession) {
	s.mu.Lock()
	s.m[state] = sess
	s.mu.Unlock()
}

func (s *SessionStore) Take(state string) (OAuthSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[state]
	if ok {
		delete(s.m, state)
	}
	return sess, ok
}

func (s *SessionStore) reapLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.ReapOnce()
		case <-s.stopCh:
			return
		}
	}
}

func (s *SessionStore) ReapOnce() {
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := time.Now().Add(-10 * time.Minute)
	for k, v := range s.m {
		if v.At.Before(cutoff) {
			delete(s.m, k)
		}
	}
}

// OAuthConfig holds the OAuth client configuration.
type OAuthConfig struct {
	ClientID     string
	ClientSecret string
	AuthorizeURL string
	TokenURL     string
	RedirectURI  string
	SessionStore *SessionStore
}

// NewOAuthStartHandler initiates the PKCE authorization flow.
func NewOAuthStartHandler(cfg OAuthConfig) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		verifier, err := auth.GenerateCodeVerifier()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		challenge := auth.GenerateCodeChallenge(verifier)

		stateBytes := make([]byte, 16)
		rand.Read(stateBytes) //nolint:errcheck
		state := hex.EncodeToString(stateBytes)

		returnTo := r.URL.Query().Get("return_to")
		if !isSafeReturnTo(returnTo) {
			returnTo = "/services/"
		}
		cfg.SessionStore.Put(state, OAuthSession{
			Verifier: verifier,
			ReturnTo: returnTo,
			At:       time.Now(),
		})

		q := url.Values{}
		q.Set("response_type", "code")
		q.Set("client_id", cfg.ClientID)
		q.Set("redirect_uri", cfg.RedirectURI)
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
		q.Set("state", state)

		http.Redirect(w, r, cfg.AuthorizeURL+"?"+q.Encode(), http.StatusFound)
	})
}

// NewOAuthCallbackHandler handles the redirect back from account-manager,
// exchanges the auth code for tokens, and sets httpOnly cookies.
func NewOAuthCallbackHandler(cfg OAuthConfig) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if errParam := r.URL.Query().Get("error"); errParam != "" {
			http.Redirect(w, r, "/services/", http.StatusFound)
			return
		}

		state := r.URL.Query().Get("state")
		code := r.URL.Query().Get("code")

		if state == "" || code == "" {
			http.Error(w, "missing state or code", http.StatusBadRequest)
			return
		}

		sess, ok := cfg.SessionStore.Take(state)
		if !ok {
			http.Error(w, "unknown or expired state", http.StatusBadRequest)
			return
		}

		tokens, err := exchangeCode(cfg, code, sess.Verifier)
		if err != nil {
			log.Printf("token exchange: %v", err)
			http.Redirect(w, r, "/services/oauth/start", http.StatusFound)
			return
		}

		setTokenCookies(w, tokens)

		returnTo := sess.ReturnTo
		if !isSafeReturnTo(returnTo) {
			returnTo = "/services/"
		}
		http.Redirect(w, r, returnTo, http.StatusFound)
	})
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

func exchangeCode(cfg OAuthConfig, code, verifier string) (*tokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", cfg.RedirectURI)
	form.Set("code_verifier", verifier)
	form.Set("client_id", cfg.ClientID)
	form.Set("client_secret", cfg.ClientSecret)

	resp, err := tokenClient.PostForm(cfg.TokenURL, form)
	if err != nil {
		return nil, fmt.Errorf("POST token: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token endpoint %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var tok tokenResponse
	if err := json.Unmarshal(body, &tok); err != nil {
		return nil, fmt.Errorf("decode token response: %w", err)
	}
	return &tok, nil
}

func setTokenCookies(w http.ResponseWriter, tok *tokenResponse) {
	http.SetCookie(w, &http.Cookie{
		Name:     "sm_token",
		Value:    tok.AccessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   tok.ExpiresIn,
	})
	if tok.RefreshToken != "" {
		http.SetCookie(w, &http.Cookie{
			Name:     "sm_refresh",
			Value:    tok.RefreshToken,
			Path:     "/",
			HttpOnly: true,
			Secure:   true,
			SameSite: http.SameSiteStrictMode,
			MaxAge:   30 * 24 * 60 * 60,
		})
	}
}

// DiscoverLogoutURL fetches end_session_endpoint from the OAuth server's discovery
// document and rebases it onto the public origin of authorizeURL, falling back to
// that origin+"/logout" if the document is unavailable or missing the field.
// This handles deployments where ACCOUNT_MANAGER_URL is an internal hostname but
// OAUTH_AUTHORIZE_URL is the public-facing URL.
func DiscoverLogoutURL(accountManagerURL, authorizeURL string) string {
	pub, err := url.Parse(authorizeURL)
	if err != nil {
		pub = &url.URL{}
	}
	publicOrigin := pub.Scheme + "://" + pub.Host
	fallback := publicOrigin + "/logout"

	resp, err := tokenClient.Get(accountManagerURL + "/.well-known/oauth-authorization-server")
	if err != nil {
		return fallback
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fallback
	}
	var doc struct {
		EndSessionEndpoint string `json:"end_session_endpoint"`
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err := json.Unmarshal(body, &doc); err != nil || doc.EndSessionEndpoint == "" {
		return fallback
	}
	// Rebase onto public origin — discovery may return an internal hostname.
	u, err := url.Parse(doc.EndSessionEndpoint)
	if err != nil {
		return fallback
	}
	return publicOrigin + u.RequestURI()
}

// NewLogoutHandler clears the sm_token and sm_refresh cookies and returns 204
// with an X-Logout-URL header pointing to the account-manager logout endpoint.
// The client follows that URL to revoke the account-manager session, preventing
// SSO from silently re-issuing tokens on the next /authorize visit.
func NewLogoutHandler(logoutURL string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		for _, name := range []string{"sm_token", "sm_refresh"} {
			http.SetCookie(w, &http.Cookie{
				Name:     name,
				Value:    "",
				Path:     "/",
				HttpOnly: true,
				Secure:   true,
				SameSite: http.SameSiteStrictMode,
				MaxAge:   -1,
			})
		}
		w.Header().Set("X-Logout-URL", logoutURL)
		w.WriteHeader(http.StatusNoContent)
	})
}
