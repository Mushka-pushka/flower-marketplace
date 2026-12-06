// Package middleware contains HTTP middleware of the order service.
package middleware

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// User roles stored in the JWT "role" claim.
const (
	RoleCustomer = "customer"
	RoleSeller   = "seller"
	RoleAdmin    = "admin"
)

type contextKey int

const (
	userIDKey contextKey = iota
	roleKey
)

// Authenticator verifies access tokens issued by the auth service and internal service tokens.
type Authenticator struct {
	jwtSecret     []byte
	internalToken []byte
}

// NewAuthenticator creates an Authenticator.
func NewAuthenticator(jwtSecret, internalToken string) *Authenticator {
	return &Authenticator{jwtSecret: []byte(jwtSecret), internalToken: []byte(internalToken)}
}

// Required allows only requests with a valid access token and stores the user ID and role
// in the context. The X-User-ID and X-User-Role headers sent by clients are never trusted.
func (a *Authenticator) Required(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, role, err := a.authenticate(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		ctx := context.WithValue(r.Context(), userIDKey, userID)
		ctx = context.WithValue(ctx, roleKey, role)
		next(w, r.WithContext(ctx))
	}
}

// RequireRole allows only authenticated users with one of the given roles.
func (a *Authenticator) RequireRole(next http.HandlerFunc, roles ...string) http.HandlerFunc {
	return a.Required(func(w http.ResponseWriter, r *http.Request) {
		if role, _ := RoleFromContext(r.Context()); !slices.Contains(roles, role) {
			writeError(w, http.StatusForbidden, "insufficient permissions")
			return
		}
		next(w, r)
	})
}

// InternalOnly allows only calls from other services that present the shared internal token.
func (a *Authenticator) InternalOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := []byte(r.Header.Get("X-Internal-Token"))
		if len(a.internalToken) == 0 || subtle.ConstantTimeCompare(token, a.internalToken) != 1 {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		next(w, r)
	}
}

// UserIDFromContext returns the authenticated user's ID.
func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIDKey).(uuid.UUID)
	return id, ok
}

// RoleFromContext returns the authenticated user's role.
func RoleFromContext(ctx context.Context) (string, bool) {
	role, ok := ctx.Value(roleKey).(string)
	return role, ok
}

func (a *Authenticator) authenticate(r *http.Request) (uuid.UUID, string, error) {
	scheme, tokenString, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || tokenString == "" {
		return uuid.Nil, "", errors.New("missing bearer token")
	}

	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(tokenString, claims, func(*jwt.Token) (any, error) {
		return a.jwtSecret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return uuid.Nil, "", err
	}

	// Only access tokens are accepted; refresh tokens are typed "refresh" and carry no role.
	if typ, _ := claims["typ"].(string); typ != "access" {
		return uuid.Nil, "", errors.New("not an access token")
	}
	subject, err := claims.GetSubject()
	if err != nil {
		return uuid.Nil, "", err
	}
	userID, err := uuid.Parse(subject)
	if err != nil {
		return uuid.Nil, "", err
	}
	role, _ := claims["role"].(string)
	if role == "" {
		return uuid.Nil, "", errors.New("token has no role")
	}
	return userID, role, nil
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": message, "code": status})
}
