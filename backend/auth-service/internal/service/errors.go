package service

import (
	"errors"
	"fmt"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/repository"
)

// Domain errors returned by the service layer.
// Handlers should compare them with errors.Is to choose HTTP status codes.
var (
	ErrInvalidInput       = errors.New("invalid input")
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidRole        = errors.New("invalid role. Allowed: customer, seller")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrAccountDisabled    = errors.New("user account is deactivated")
	ErrInvalidOldPassword = errors.New("invalid old password")
	ErrInvalidToken       = errors.New("invalid token")
	ErrSelfDeactivation   = errors.New("you cannot deactivate your own account")
	ErrPhoneTaken         = errors.New("phone number already registered")

	// Re-exported so handlers do not import the repository package.
	ErrUserNotFound = repository.ErrUserNotFound
	ErrShopNotFound = repository.ErrShopNotFound
)

// invalidInput wraps ErrInvalidInput with a human-readable reason.
func invalidInput(reason string) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, reason)
}
