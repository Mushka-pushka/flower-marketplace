package models

import (
	"time"

	"github.com/google/uuid"
)

// Review is a customer review of a product, optionally answered by the seller.
type Review struct {
	ID             uuid.UUID  `json:"id" db:"id" format:"uuid" binding:"required"`
	ProductID      uuid.UUID  `json:"product_id" db:"product_id" format:"uuid" binding:"required"`
	UserID         uuid.UUID  `json:"user_id" db:"user_id" format:"uuid" binding:"required"`
	OrderID        *uuid.UUID `json:"order_id,omitempty" db:"order_id" format:"uuid"`
	Rating         int        `json:"rating" db:"rating" minimum:"1" maximum:"5" binding:"required"`
	Comment        string     `json:"comment" db:"comment" binding:"required"`
	IsApproved     bool       `json:"is_approved" db:"is_approved" binding:"required"`
	Reply          *string    `json:"reply,omitempty" db:"reply"`
	ReplyCreatedAt *time.Time `json:"reply_created_at,omitempty" db:"reply_created_at" format:"date-time"`
	ReplyUpdatedAt *time.Time `json:"reply_updated_at,omitempty" db:"reply_updated_at" format:"date-time"`
	CreatedAt      time.Time  `json:"created_at" db:"created_at" format:"date-time" binding:"required"`
	UpdatedAt      time.Time  `json:"updated_at" db:"updated_at" format:"date-time" binding:"required"`
}

// ReviewWithUser is a review enriched with the author's public data.
// The author's email is intentionally not exposed.
type ReviewWithUser struct {
	Review
	UserName    string     `json:"user_name" binding:"required"`
	UserAvatar  *string    `json:"user_avatar,omitempty"`
	ProductName string     `json:"product_name,omitempty"`
	ShopID      *uuid.UUID `json:"shop_id,omitempty" format:"uuid"`
}

// CreateReviewRequest is the payload for creating a review.
// The product is taken from the URL, the author from the access token.
type CreateReviewRequest struct {
	OrderID *uuid.UUID `json:"order_id" format:"uuid"`
	Rating  int        `json:"rating" binding:"required,min=1,max=5" minimum:"1" maximum:"5" example:"5"`
	Comment string     `json:"comment" binding:"required" maxLength:"2000" example:"Цветы свежие, доставили вовремя"`
}

// UpdateReviewRequest is the payload for replacing the author's review (PUT semantics).
type UpdateReviewRequest struct {
	Rating  int    `json:"rating" binding:"required,min=1,max=5" minimum:"1" maximum:"5"`
	Comment string `json:"comment" binding:"required" maxLength:"2000"`
}

// ReplyRequest is the payload for a seller's reply to a review.
type ReplyRequest struct {
	Text string `json:"text" binding:"required" maxLength:"1000" example:"Спасибо за отзыв!"`
}
