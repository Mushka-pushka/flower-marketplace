package models

import (
	"time"

	"github.com/google/uuid"
)

// CartItem is a product placed in a user's cart.
type CartItem struct {
	ID        uuid.UUID `json:"id" db:"id" format:"uuid" binding:"required"`
	UserID    uuid.UUID `json:"user_id" db:"user_id" format:"uuid" binding:"required"`
	ProductID uuid.UUID `json:"product_id" db:"product_id" format:"uuid" binding:"required"`
	Quantity  int       `json:"quantity" db:"quantity" binding:"required"`
	CreatedAt time.Time `json:"created_at" db:"created_at" format:"date-time" binding:"required"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at" format:"date-time" binding:"required"`
}

// CartItemWithProduct is a cart item enriched with product data.
type CartItemWithProduct struct {
	CartItem
	ProductName  string  `json:"product_name" binding:"required"`
	ProductPrice float64 `json:"product_price" binding:"required"` // Цена в белорусских рублях
	ProductImage string  `json:"product_image,omitempty"`
	TotalPrice   float64 `json:"total_price" binding:"required"` // Стоимость в белорусских рублях (quantity * price)
}

// AddToCartRequest is the payload for adding a product to the cart.
type AddToCartRequest struct {
	ProductID uuid.UUID `json:"product_id" binding:"required" format:"uuid"`
	Quantity  int       `json:"quantity" binding:"required,min=1" minimum:"1" maximum:"99" example:"1"`
}

// UpdateCartRequest is the payload for changing the quantity of a cart item.
type UpdateCartRequest struct {
	Quantity int `json:"quantity" binding:"required,min=1" minimum:"1" maximum:"99" example:"2"`
}
