package api

import (
	"log"
	"net/http"
	"time"

	"service-manager/internal/auth"
)

// NewBackchannelLogoutHandler handles POST /api/auth/backchannel-logout.
// account-manager POSTs a signed logout token here when a user logs out;
// we add them to the denylist so their existing sm_token is rejected immediately.
func NewBackchannelLogoutHandler(denylist *auth.Denylist, keys auth.KeyProvider) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		tokenStr := r.FormValue("logout_token")
		if tokenStr == "" {
			http.Error(w, "missing logout_token", http.StatusBadRequest)
			return
		}
		claims, err := auth.VerifyToken(tokenStr, keys.PublicKey())
		if err != nil {
			log.Printf("backchannel logout: invalid token: %v", err)
			http.Error(w, "invalid token", http.StatusUnauthorized)
			return
		}
		// Verify this is a logout token and not a regular access token.
		events, ok := claims["events"].(map[string]any)
		if !ok {
			http.Error(w, "not a logout token", http.StatusBadRequest)
			return
		}
		if _, ok := events["http://schemas.openid.net/event/backchannel-logout"]; !ok {
			http.Error(w, "not a logout token", http.StatusBadRequest)
			return
		}
		sub, _ := claims["sub"].(string)
		if sub == "" {
			http.Error(w, "missing sub", http.StatusBadRequest)
			return
		}
		denylist.Add(sub, time.Now())
		w.WriteHeader(http.StatusNoContent)
	})
}
