package models

import (
	"time"

	"github.com/google/uuid"
)

// Supported values of SearchRequest.SortBy.
const (
	SortPriceAsc  = "price_asc"
	SortPriceDesc = "price_desc"
	SortRating    = "rating"
	SortRelevance = "relevance"
	SortNewest    = "newest"
)

// Product is a flower or a bouquet offered by a shop.
type Product struct {
	ID          uuid.UUID `json:"id" db:"id" format:"uuid" binding:"required"`
	ShopID      uuid.UUID `json:"shop_id" db:"shop_id" format:"uuid" binding:"required"`
	ShopName    string    `json:"shop_name,omitempty" db:"-"`
	CategoryID  uuid.UUID `json:"category_id" db:"category_id" format:"uuid" binding:"required"`
	Name        string    `json:"name" db:"name" example:"Букет из 25 красных роз" binding:"required"`
	Slug        string    `json:"slug" db:"slug" example:"buket-25-krasnyh-roz" binding:"required"`
	Description string    `json:"description,omitempty" db:"description"`
	Price       float64   `json:"price" db:"price" example:"89.90" binding:"required"`
	OldPrice    *float64  `json:"old_price,omitempty" db:"old_price"`
	Stock       int       `json:"stock" db:"stock" binding:"required"`
	Unit        string    `json:"unit" db:"unit" example:"букет" binding:"required"`
	Packaging   string    `json:"packaging,omitempty" db:"packaging"`
	Tags        []string  `json:"tags" db:"tags"`
	IsActive    bool      `json:"is_active" db:"is_active" binding:"required"`
	IsFeatured  bool      `json:"is_featured" db:"is_featured" binding:"required"`
	Rating      float64   `json:"rating" db:"rating" binding:"required"`
	ViewsCount  int       `json:"views_count" db:"views_count" binding:"required"`
	Images      []string  `json:"images,omitempty" db:"-"`
	CreatedAt   time.Time `json:"created_at" db:"created_at" format:"date-time" binding:"required"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at" format:"date-time" binding:"required"`
}

// ProductImage is a photo of a product.
type ProductImage struct {
	ID        uuid.UUID `json:"id" db:"id" format:"uuid"`
	ProductID uuid.UUID `json:"product_id" db:"product_id" format:"uuid"`
	ImageURL  string    `json:"image_url" db:"image_url"`
	IsMain    bool      `json:"is_main" db:"is_main"`
	SortOrder int       `json:"sort_order" db:"sort_order"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// CreateProductRequest is the payload for creating a product.
// The shop is the authenticated seller's shop, it is never taken from the request.
// Photos are uploaded separately as multipart form data.
type CreateProductRequest struct {
	CategoryID  uuid.UUID `json:"category_id" binding:"required" format:"uuid"`
	Name        string    `json:"name" binding:"required" maxLength:"150" example:"Букет из 25 красных роз"`
	Description string    `json:"description" maxLength:"5000"`
	Price       float64   `json:"price" binding:"required,gt=0" minimum:"0.01" example:"89.90"`
	OldPrice    *float64  `json:"old_price"`
	Stock       int       `json:"stock" binding:"gte=0" minimum:"0"`
	Unit        string    `json:"unit" maxLength:"20" example:"букет"`
	Packaging   string    `json:"packaging" maxLength:"100"`
	Tags        []string  `json:"tags"`
	IsFeatured  bool      `json:"is_featured"`
}

// UpdateProductRequest is the payload for partially updating a product (PATCH semantics).
// Fields that are absent from the request are left unchanged.
type UpdateProductRequest struct {
	Name        *string  `json:"name,omitempty" maxLength:"150"`
	Description *string  `json:"description,omitempty" maxLength:"5000"`
	Price       *float64 `json:"price,omitempty" minimum:"0.01"`
	OldPrice    *float64 `json:"old_price,omitempty"`
	// ClearOldPrice removes the old (crossed-out) price. old_price cannot do it: an absent field and null
	// both decode to nil and mean "keep". Must not be combined with old_price.
	ClearOldPrice bool       `json:"clear_old_price,omitempty"`
	Stock         *int       `json:"stock,omitempty" minimum:"0"`
	Unit          *string    `json:"unit,omitempty" maxLength:"20"`
	Packaging     *string    `json:"packaging,omitempty" maxLength:"100"`
	Tags          []string   `json:"tags,omitempty"`
	IsActive      *bool      `json:"is_active,omitempty"`
	IsFeatured    *bool      `json:"is_featured,omitempty"`
	CategoryID    *uuid.UUID `json:"category_id,omitempty" format:"uuid"`
}

// SearchRequest holds the filters of a product search. Values are read from the query string.
type SearchRequest struct {
	Query    string   `form:"query" json:"query"`
	Category string   `form:"category" json:"category"`
	City     string   `form:"city" json:"city"`
	Tags     []string `form:"tags" json:"tags"`
	MinPrice *float64 `form:"min_price" json:"min_price"`
	MaxPrice *float64 `form:"max_price" json:"max_price"`
	Limit    int      `form:"limit" json:"limit" default:"24" maximum:"100"`
	Offset   int      `form:"offset" json:"offset" default:"0"`
	SortBy   string   `form:"sort_by" json:"sort_by" enums:"price_asc,price_desc,rating,relevance,newest"`
}

// SearchResponse is a page of search results.
type SearchResponse struct {
	Items    []Product `json:"items"`
	Total    int64     `json:"total"`
	Limit    int       `json:"limit"`
	Offset   int       `json:"offset"`
	Query    string    `json:"query,omitempty"`
	TagsUsed []string  `json:"tags_used,omitempty"`
	SortBy   string    `json:"sort_by,omitempty"`
	HasMore  bool      `json:"has_more"`
}

// StockItem describes a quantity of a product to take from stock.
type StockItem struct {
	ProductID uuid.UUID `json:"product_id" binding:"required" format:"uuid"`
	Quantity  int       `json:"quantity" binding:"required,min=1" minimum:"1"`
}

// ReservedItem is a reserved stock line with the data the order service needs to price an order.
type ReservedItem struct {
	ProductID uuid.UUID `json:"product_id" format:"uuid" binding:"required"`
	ShopID    uuid.UUID `json:"shop_id" format:"uuid" binding:"required"`
	Name      string    `json:"name" example:"Букет из 25 роз" binding:"required"`
	Packaging string    `json:"packaging,omitempty" example:"Крафт"`
	Price     float64   `json:"price" example:"2500" binding:"required"`
	Quantity  int       `json:"quantity" example:"2" binding:"required"`
}
