package api

import (
	"context"
	"log"
	"net/http"
	"runtime/debug"

	"qilianpatrol/internal/domain"
)

type contextKey string

const roleKey contextKey = "role"

// roleFromRequest extracts the role set by the role middleware.
func roleFromRequest(r *http.Request) domain.Role {
	if v, ok := r.Context().Value(roleKey).(domain.Role); ok {
		return v
	}
	return ""
}

// RoleMiddleware reads the X-Role header and stashes the role in the request
// context. An invalid or missing role is allowed through (handlers enforce
// specific permissions) but recorded as empty.
func RoleMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role := domain.Role(r.Header.Get("X-Role"))
		if role != "" && !role.Valid() {
			writeError(w, http.StatusBadRequest, "invalid X-Role header")
			return
		}
		ctx := context.WithValue(r.Context(), roleKey, role)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RecoverMiddleware catches panics and returns 500.
func RecoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v\n%s", rec, debug.Stack())
				writeError(w, http.StatusInternalServerError, "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// requireRole reports whether the request carries one of the allowed roles; if
// not it writes a 403 and returns false.
func requireRole(w http.ResponseWriter, r *http.Request, allowed ...domain.Role) bool {
	role := roleFromRequest(r)
	for _, a := range allowed {
		if role == a {
			return true
		}
	}
	writeError(w, http.StatusForbidden, "role not permitted for this operation")
	return false
}
