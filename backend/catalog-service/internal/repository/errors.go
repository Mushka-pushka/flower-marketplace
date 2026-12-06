// Package repository contains PostgreSQL data access code of the catalog service.
package repository

import "errors"

// Errors returned by repositories. The service layer translates them to domain errors.
var (
	ErrProductNotFound   = errors.New("product not found")
	ErrSlugExists        = errors.New("slug already exists")
	ErrInsufficientStock = errors.New("not enough stock")
	ErrShopNotFound      = errors.New("shop not found")

	ErrCategoryNotFound    = errors.New("category not found")
	ErrCategorySlugExists  = errors.New("category with this slug already exists")
	ErrCategoryHasProducts = errors.New("cannot delete category with existing products")
	ErrCategoryHasChildren = errors.New("cannot delete category with subcategories")

	ErrCartItemNotFound = errors.New("cart item not found")
	ErrAddressNotFound  = errors.New("address not found")
	ErrReviewNotFound   = errors.New("review not found")
	ErrReviewExists     = errors.New("review already exists for this product")
	ErrPurchaseNotFound = errors.New("purchase not found")
)
