package auth

import (
	"encoding/json"
	"net/http"
	"time"
)

// NewMiddleware returns an HTTP middleware that requires an admin access token
// issued for service-manager in the sm_token cookie. It returns 401 JSON for a
// missing or invalid token, so the SPA can redirect to /services/oauth/start,
// and 403 JSON for a user who is not an admin.
func NewMiddleware(keys KeyProvider, denylist *Denylist, issuer string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie("sm_token")
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, "unauthenticated")
				return
			}
			claims, err := VerifyAccessToken(cookie.Value, keys.PublicKey(), issuer)
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, "unauthenticated")
				return
			}
			sub, _ := claims["sub"].(string)
			iat, _ := claims["iat"].(float64)
			if denylist.IsDenied(sub, time.Unix(int64(iat), 0)) {
				writeJSONError(w, http.StatusUnauthorized, "unauthenticated")
				return
			}
			if admin, _ := claims["admin"].(bool); !admin {
				// Not 401: single sign-on returns the same user, so the page would loop.
				writeJSONError(w, http.StatusForbidden, "forbidden")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func writeJSONError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": code}) //nolint:errcheck
}
