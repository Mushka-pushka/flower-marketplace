// Package handlers contains the HTTP handlers of the order service.
package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/middleware"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
)

const maxBodyBytes = 1 << 20

// ErrorResponse is the body of every error response.
type ErrorResponse struct {
	Error string `json:"error" example:"order not found"`
	Code  int    `json:"code" example:"404"`
}

// MessageResponse is a short confirmation message.
type MessageResponse struct {
	Message string `json:"message" example:"Заказ отменён"`
}

var statusByKind = map[service.Kind]int{
	service.KindInvalid:     http.StatusBadRequest,
	service.KindForbidden:   http.StatusForbidden,
	service.KindNotFound:    http.StatusNotFound,
	service.KindConflict:    http.StatusConflict,
	service.KindUnavailable: http.StatusServiceUnavailable,
}

func respondJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if payload != nil {
		_ = json.NewEncoder(w).Encode(payload)
	}
}

func respondError(w http.ResponseWriter, status int, message string) {
	respondJSON(w, status, ErrorResponse{Error: message, Code: status})
}

// writeServiceError maps expected service errors to their HTTP status and hides unexpected ones.
func writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	if kind, ok := service.KindOf(err); ok {
		respondError(w, statusByKind[kind], err.Error())
		return
	}
	slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	respondError(w, http.StatusInternalServerError, "internal server error")
}

// decodeJSON reads a size-limited JSON body; it writes the error response and returns false on failure.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			respondError(w, http.StatusRequestEntityTooLarge, "request body is too large")
			return false
		}
		respondError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

// pathUUID parses a UUID path parameter; it writes the error response and returns false on failure.
func pathUUID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid "+name)
		return uuid.Nil, false
	}
	return id, true
}

// actorFrom returns the user authenticated by the middleware.
func actorFrom(r *http.Request) service.Actor {
	id, _ := middleware.UserIDFromContext(r.Context())
	role, _ := middleware.RoleFromContext(r.Context())
	return service.Actor{ID: id, Role: role}
}
