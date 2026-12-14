package models

import (
	"time"

	"github.com/google/uuid"
)

// SellerWithUser is a seller's shop joined with the owner's account data.
type SellerWithUser struct {
	ShopID     uuid.UUID `json:"shop_id" format:"uuid"`
	ShopName   string    `json:"shop_name"`
	ShopDesc   string    `json:"shop_description,omitempty"`
	IsVerified bool      `json:"is_verified"`
	Rating     float64   `json:"rating"`
	UserID     uuid.UUID `json:"user_id" format:"uuid"`
	Email      string    `json:"email"`
	Phone      string    `json:"phone"`
	FirstName  string    `json:"first_name"`
	LastName   string    `json:"last_name"`
	IsActive   bool      `json:"is_active"`
	CreatedAt  time.Time `json:"created_at" format:"date-time"`
}

// VerifySellerRequest is the payload for approving or rejecting a shop.
type VerifySellerRequest struct {
	ShopID uuid.UUID `json:"shop_id" binding:"required" format:"uuid"`
	Verify bool      `json:"verify"` // true to approve, false to reject
}

// UpdateUserStatusRequest is the payload for blocking or unblocking a user.
type UpdateUserStatusRequest struct {
	UserID   uuid.UUID `json:"user_id" binding:"required" format:"uuid"`
	IsActive bool      `json:"is_active"`
}

// UsersListRequest holds filters and pagination for the admin users list.
// Values are read from the query string by the handler.
type UsersListRequest struct {
	Role     string
	Search   string
	IsActive *bool
	Limit    int
	Offset   int
}

// UserDetails is the detailed user information shown to administrators.
type UserDetails struct {
	ID        uuid.UUID `json:"id" format:"uuid"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	Role      string    `json:"role" enums:"customer,seller,admin"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at" format:"date-time"`
	UpdatedAt time.Time `json:"updated_at" format:"date-time"`
	Shop      *ShopInfo `json:"shop,omitempty"`
}

// ShopInfo is a short description of a seller's shop.
type ShopInfo struct {
	ID         uuid.UUID `json:"id" format:"uuid"`
	Name       string    `json:"name"`
	City       string    `json:"city,omitempty"`
	IsVerified bool      `json:"is_verified"`
	Rating     float64   `json:"rating"`
}

// UsersListResponse is a paginated list of users.
type UsersListResponse struct {
	Users   []UserDetails `json:"users"`
	Total   int64         `json:"total"`
	Limit   int           `json:"limit"`
	Offset  int           `json:"offset"`
	HasMore bool          `json:"has_more"`
}

// AdminStats contains aggregated platform statistics.
type AdminStats struct {
	TotalUsers      int64            `json:"total_users"`
	UsersByRole     map[string]int64 `json:"users_by_role"`
	TotalShops      int64            `json:"total_shops"`
	VerifiedShops   int64            `json:"verified_shops"`
	TotalOrders     int64            `json:"total_orders"`
	OrdersByStatus  map[string]int64 `json:"orders_by_status"`
	TotalRevenue    float64          `json:"total_revenue"`
	PlatformRevenue float64          `json:"platform_revenue"`
	TotalProducts   int64            `json:"total_products"`
	ActiveProducts  int64            `json:"active_products"`
	TotalCategories int64            `json:"total_categories"`
}

// DailyStat contains orders count and revenue for one day.
type DailyStat struct {
	Date        string  `json:"date" example:"2026-12-06"`
	OrdersCount int     `json:"orders_count"`
	Revenue     float64 `json:"revenue"`
}
