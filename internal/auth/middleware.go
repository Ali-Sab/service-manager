package auth

import (
	"encoding/json"
	"net/http"
	"time"
)

// NewMiddleware returns an HTTP middleware that requires a valid RS256 JWT
// in the sm_token cookie. Returns 401 JSON on failure so the SPA can handle
// the redirect to /services/oauth/start.
func NewMiddleware(keys KeyProvider, denylist *Denylist) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie("sm_token")
			if err != nil {
				writeUnauthorized(w)
				return
			}
			claims, err := VerifyToken(cookie.Value, keys.PublicKey())
			if err != nil {
				writeUnauthorized(w)
				return
			}
			sub, _ := claims["sub"].(string)
			iat, _ := claims["iat"].(float64)
			if denylist.IsDenied(sub, time.Unix(int64(iat), 0)) {
				writeUnauthorized(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(map[string]string{"error": "unauthenticated"}) //nolint:errcheck
}
