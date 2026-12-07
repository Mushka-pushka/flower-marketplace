package models

import (
	"time"

	"github.com/google/uuid"
)

// Favorite is a product marked as favorite by a user.
type Favorite struct {
	ID        uuid.UUID `json:"id" db:"id" format:"uuid" binding:"required"`
	UserID    uuid.UUID `json:"user_id" db:"user_id" format:"uuid" binding:"required"`
	ProductID uuid.UUID `json:"product_id" db:"product_id" format:"uuid" binding:"required"`
	CreatedAt time.Time `json:"created_at" db:"created_at" format:"date-time" binding:"required"`
}

// FavoriteWithProduct is a favorite enriched with product data.
type FavoriteWithProduct struct {
	Favorite
	ProductName  string  `json:"product_name" binding:"required"`
	ProductPrice float64 `json:"product_price" binding:"required"`
	ProductImage string  `json:"product_image,omitempty"`
	ProductSlug  string  `json:"product_slug" binding:"required"`
}

// FavoriteStatus tells whether a product is in the user's favorites.
type FavoriteStatus struct {
	IsFavorite bool `json:"is_favorite" binding:"required"`
}
