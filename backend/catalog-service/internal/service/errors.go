// Package service contains the business logic of the catalog service.
package service

import (
	"errors"
	"fmt"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
)

// Domain errors returned by the service layer.
// Handlers should compare them with errors.Is to choose HTTP status codes.
var (
	ErrInvalidInput = errors.New("invalid input")
	ErrNoPurchase   = errors.New("only customers who received the product can review it")

	// Re-exported so handlers do not import the repository package.
	ErrProductNotFound     = repository.ErrProductNotFound
	ErrShopNotFound        = repository.ErrShopNotFound
	ErrCategoryNotFound    = repository.ErrCategoryNotFound
	ErrCartItemNotFound    = repository.ErrCartItemNotFound
	ErrAddressNotFound     = repository.ErrAddressNotFound
	ErrReviewNotFound      = repository.ErrReviewNotFound
	ErrSlugExists          = repository.ErrSlugExists
	ErrCategorySlugExists  = repository.ErrCategorySlugExists
	ErrCategoryHasProducts = repository.ErrCategoryHasProducts
	ErrCategoryHasChildren = repository.ErrCategoryHasChildren
	ErrReviewExists        = repository.ErrReviewExists
	ErrInsufficientStock   = repository.ErrInsufficientStock
)

// invalidInput wraps ErrInvalidInput with a human-readable reason.
func invalidInput(reason string) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, reason)
}
