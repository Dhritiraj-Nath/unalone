package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

type identityContextKey struct{}

// Identity represents the authenticated caller extracted from a Bearer access token.
type Identity struct {
	UserID string
	Role   domain.UserRole
}

// WithUser attaches the authenticated caller's userID and role to ctx.
func WithUser(ctx context.Context, userID string, role domain.UserRole) context.Context {
	return context.WithValue(ctx, identityContextKey{}, Identity{
		UserID: userID,
		Role:   role,
	})
}

// CurrentUser retrieves the authenticated caller from ctx.
func CurrentUser(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(identityContextKey{}).(Identity)
	if !ok || id.UserID == "" {
		return Identity{}, false
	}
	return id, true
}

// Middleware validates the Authorization Bearer token and populates request context.
func Middleware(authenticator domain.Authenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := extractBearerToken(r.Header.Get("Authorization"))
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid bearer token")
				return
			}
			userID, role, err := authenticator.VerifyAccessToken(token)
			if err != nil || userID == "" {
				writeAuthError(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
				return
			}
			ctx := WithUser(r.Context(), userID, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole rejects requests whose authenticated role does not match required.
func RequireRole(required domain.UserRole) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := CurrentUser(r.Context())
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
				return
			}
			if id.Role != required {
				writeAuthError(w, http.StatusForbidden, "forbidden", "insufficient permissions")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func extractBearerToken(header string) (string, bool) {
	if header == "" {
		return "", false
	}
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

func writeAuthError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"code":  code,
		"error": msg,
	})
}
