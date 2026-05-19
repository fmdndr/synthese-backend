// File: internal/gateway/middleware.go
package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/fmd/synthese/internal/auth"
)

// ctxKey is unexported to prevent collisions with other packages' context keys.
type ctxKey int

const userIDKey ctxKey = iota

// errorBody is the canonical error envelope for the REST API.
//
//	{ "error": "description", "code": 400 }
type errorBody struct {
	Error string `json:"error"`
	Code  int    `json:"code"`
}

// JWTAuth produces a chi-compatible middleware that requires
// "Authorization: Bearer <token>" and injects the parsed UUID into context.
func JWTAuth(v *auth.Validator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if h == "" {
				writeError(w, http.StatusUnauthorized, "missing authorization header")
				return
			}
			const prefix = "Bearer "
			if !strings.HasPrefix(h, prefix) {
				writeError(w, http.StatusUnauthorized, "invalid authorization scheme")
				return
			}
			raw := strings.TrimSpace(h[len(prefix):])
			if raw == "" {
				writeError(w, http.StatusUnauthorized, "empty bearer token")
				return
			}
			uid, err := v.UserID(raw)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "invalid or expired token")
				return
			}
			ctx := context.WithValue(r.Context(), userIDKey, uid)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// userIDFromContext extracts the authenticated user UUID injected by JWTAuth.
func userIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	v, ok := ctx.Value(userIDKey).(uuid.UUID)
	return v, ok
}

// writeJSON serializes v as JSON with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// writeError emits the standardized error envelope.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorBody{Error: msg, Code: status})
}

