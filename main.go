package main

import (
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

	"service-manager/internal/api"
	"service-manager/internal/auth"
	"service-manager/internal/docker"
	"service-manager/internal/system"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8082"
	}

	accountManagerURL := mustEnv("ACCOUNT_MANAGER_URL")
	jwksURL := accountManagerURL + "/.well-known/jwks.json"
	// The public issuer, not the internal ACCOUNT_MANAGER_URL.
	issuer := mustEnv("JWT_ISSUER")

	keys, err := auth.NewJWKSKeyProvider(jwksURL)
	if err != nil {
		log.Fatalf("load JWKS from %s: %v", jwksURL, err)
	}

	authorizeURL := mustEnv("OAUTH_AUTHORIZE_URL")
	redirectURI := mustEnv("OAUTH_REDIRECT_URI")
	oauthCfg := api.OAuthConfig{
		ClientID:     mustEnv("OAUTH_CLIENT_ID"),
		ClientSecret: mustEnv("OAUTH_CLIENT_SECRET"),
		AuthorizeURL: authorizeURL,
		TokenURL:     accountManagerURL + "/token",
		RedirectURI:  redirectURI,
		SessionStore: api.NewSessionStore(),
	}

	// Derive the service-manager origin from OAUTH_REDIRECT_URI so the
	// post_logout_redirect_uri shares an origin with the registered callback,
	// satisfying account-manager's origin check.
	smOrigin := ""
	if u, err := url.Parse(redirectURI); err == nil && u.Host != "" {
		smOrigin = u.Scheme + "://" + u.Host
	}
	amLogoutURL := api.DiscoverLogoutURL(accountManagerURL, authorizeURL)
	if smOrigin != "" {
		amLogoutURL += "?post_logout_redirect_uri=" + url.QueryEscape(smOrigin+"/services/oauth/start")
	}

	dockerClient := docker.NewClientFromEnv()
	metricsReader := system.ProcMetricsReader{}

	distDir := os.Getenv("DIST_DIR")
	if distDir == "" {
		distDir = "/dist"
	}

	mux := newMux(keys, issuer, oauthCfg, amLogoutURL, dockerClient, metricsReader, distDir)

	log.Printf("service-manager listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func newMux(keys auth.KeyProvider, issuer string, oauthCfg api.OAuthConfig, amLogoutURL string, dockerClient docker.DockerClient, metricsReader system.MetricsReader, distDir string) http.Handler {
	denylist := auth.NewDenylist()
	authMiddleware := auth.NewMiddleware(keys, denylist, issuer)
	mux := http.NewServeMux()

	// Create handlers once, registered under both bare paths (nginx strips /services/)
	// and /services/ prefixed paths (direct access in test environment).
	oauthStartH := api.NewOAuthStartHandler(oauthCfg)
	oauthCallbackH := api.NewOAuthCallbackHandler(oauthCfg)
	logoutH := api.NewLogoutHandler(amLogoutURL)
	backchannelH := api.NewBackchannelLogoutHandler(denylist, keys)
	containersH := authMiddleware(api.NewContainersHandler(dockerClient))
	systemH := authMiddleware(api.NewSystemHandler(metricsReader))

	// Health check — public, no auth
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Bare paths — used via nginx (which strips the /services/ prefix)
	mux.Handle("/oauth/start", oauthStartH)
	mux.Handle("/oauth/callback", oauthCallbackH)
	mux.Handle("/api/auth/logout", logoutH)
	mux.Handle("/api/auth/backchannel-logout", backchannelH)
	mux.Handle("/api/containers", containersH)
	mux.Handle("/api/system", systemH)

	// /services/ prefixed paths — used in test environment without nginx
	mux.Handle("/services/oauth/start", oauthStartH)
	mux.Handle("/services/oauth/callback", oauthCallbackH)
	mux.Handle("/services/api/auth/logout", logoutH)
	mux.Handle("/services/api/auth/backchannel-logout", backchannelH)
	mux.Handle("/services/api/containers", containersH)
	mux.Handle("/services/api/system", systemH)

	// SPA static files at /services/ — only if distDir is set and exists
	if distDir != "" {
		if fi, err := os.Stat(distDir); err == nil && fi.IsDir() {
			distFS := os.DirFS(distDir)
			mux.Handle("/services/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Strip the /services/ prefix to get the path within the dist FS.
				p := strings.TrimPrefix(r.URL.Path, "/services/")
				if p == "" {
					p = "index.html"
				}
				// Fall back to index.html for SPA client-side routes.
				if _, err := fs.Stat(distFS, p); err != nil {
					p = "index.html"
				}
				// Use the original r (not a modified clone) so r.URL.Path stays as
				// /services/... — Go's file server redirects any request whose URL
				// path ends in /index.html, which would loop if we rewrote the path.
				http.ServeFileFS(w, r, distFS, p)
			}))
		}
	}

	return mux
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("required env var %s is not set", key)
	}
	return v
}
