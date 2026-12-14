package models

import (
	"time"

	"github.com/google/uuid"
)

// Shop is the database entity of a seller's shop.
type Shop struct {
	ID          uuid.UUID `json:"id" db:"id" format:"uuid"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description,omitempty" db:"description"`
	City        string    `json:"city,omitempty" db:"city"`
	SellerID    uuid.UUID `json:"seller_id" db:"seller_id" format:"uuid"`
	IsVerified  bool      `json:"is_verified" db:"is_verified"`
	Rating      float64   `json:"rating" db:"rating"`
	CreatedAt   time.Time `json:"created_at" db:"created_at" format:"date-time"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at" format:"date-time"`
}
