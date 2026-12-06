// Package middleware contains HTTP middleware of the catalog service.
package middleware

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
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

const internalTokenHeader = "X-Internal-Token"

type contextKey int

const (
	userIDKey contextKey = iota
	roleKey
)

// Authenticator verifies access tokens and internal service tokens.
type Authenticator struct {
	jwtSecret     []byte
	internalToken []byte
}

// NewAuthenticator creates an Authenticator.
func NewAuthenticator(jwtSecret, internalToken string) *Authenticator {
	return &Authenticator{jwtSecret: []byte(jwtSecret), internalToken: []byte(internalToken)}
}

// Required allows only requests with a valid access token and stores the user ID and role in the context.
// The client-supplied X-User-ID header is never trusted.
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

// RequireRole allows only authenticated users with the given role.
func (a *Authenticator) RequireRole(role string, next http.HandlerFunc) http.HandlerFunc {
	return a.Required(func(w http.ResponseWriter, r *http.Request) {
		if got, _ := RoleFromContext(r.Context()); got != role {
			writeError(w, http.StatusForbidden, "insufficient permissions")
			return
		}
		next(w, r)
	})
}

// InternalOnly allows only calls from other services that present the internal token.
func (a *Authenticator) InternalOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := []byte(r.Header.Get(internalTokenHeader))
		if subtle.ConstantTimeCompare(token, a.internalToken) != 1 {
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
	header := r.Header.Get("Authorization")
	scheme, tokenString, found := strings.Cut(header, " ")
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

	// Only access tokens (claim "typ" = "access") are accepted; refresh tokens are rejected.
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
