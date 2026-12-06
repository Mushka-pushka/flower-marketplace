package models

import (
	"time"

	"github.com/google/uuid"
)

// Category is a product category.
type Category struct {
	ID          uuid.UUID  `json:"id" db:"id" format:"uuid"`
	Name        string     `json:"name" db:"name" example:"Розы"`
	Slug        string     `json:"slug" db:"slug" example:"rozy"`
	Description string     `json:"description,omitempty" db:"description"`
	ParentID    *uuid.UUID `json:"parent_id,omitempty" db:"parent_id" format:"uuid"`
	ImageURL    string     `json:"image_url,omitempty" db:"image_url"`
	SortOrder   int        `json:"sort_order" db:"sort_order"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
}

// CategoryWithCount is a category with the number of its products.
type CategoryWithCount struct {
	Category
	ProductCount int `json:"product_count"`
}

// CreateCategoryRequest is the payload for creating a category (administrators only).
type CreateCategoryRequest struct {
	Name        string     `json:"name" binding:"required" maxLength:"100" example:"Розы"`
	Slug        string     `json:"slug" binding:"required" maxLength:"100" example:"rozy"`
	Description string     `json:"description" maxLength:"1000"`
	ParentID    *uuid.UUID `json:"parent_id" format:"uuid"`
	ImageURL    string     `json:"image_url" maxLength:"500"`
	SortOrder   int        `json:"sort_order"`
}

// UpdateCategoryRequest is the payload for replacing a category (PUT semantics: all fields are replaced).
type UpdateCategoryRequest struct {
	Name        string     `json:"name" binding:"required" maxLength:"100"`
	Slug        string     `json:"slug" binding:"required" maxLength:"100"`
	Description string     `json:"description" maxLength:"1000"`
	ParentID    *uuid.UUID `json:"parent_id" format:"uuid"`
	ImageURL    string     `json:"image_url" maxLength:"500"`
	SortOrder   int        `json:"sort_order"`
}
