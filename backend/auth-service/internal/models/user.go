package models

import (
	"time"

	"github.com/google/uuid"
)

// User roles supported by the platform.
const (
	RoleCustomer = "customer"
	RoleSeller   = "seller"
	RoleAdmin    = "admin"
)

// User is the database entity of a platform user.
type User struct {
	ID           uuid.UUID  `json:"id" db:"id" format:"uuid"`
	Email        string     `json:"email" db:"email"`
	Phone        string     `json:"phone,omitempty" db:"phone"`
	PasswordHash string     `json:"-" db:"password_hash"`
	FirstName    string     `json:"first_name,omitempty" db:"first_name"`
	LastName     string     `json:"last_name,omitempty" db:"last_name"`
	Role         string     `json:"role" db:"role"`
	IsActive     bool       `json:"is_active" db:"is_active"`
	AvatarURL    *string    `json:"avatar_url,omitempty" db:"avatar_url"`
	ShopID       *uuid.UUID `json:"shop_id,omitempty" db:"shop_id" format:"uuid"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at" format:"date-time"`
	UpdatedAt    time.Time  `json:"updated_at" db:"updated_at" format:"date-time"`
}

// ToResponse converts the entity to a public representation without sensitive fields.
func (u *User) ToResponse() UserResponse {
	return UserResponse{
		ID:        u.ID,
		Email:     u.Email,
		Phone:     u.Phone,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Role:      u.Role,
		IsActive:  u.IsActive,
		AvatarURL: u.AvatarURL,
		ShopID:    u.ShopID,
		CreatedAt: u.CreatedAt,
	}
}

// RegisterRequest is the payload for user registration.
type RegisterRequest struct {
	Email     string `json:"email" binding:"required,email" example:"anna@example.com"`
	Password  string `json:"password" binding:"required,min=6" minLength:"6" example:"secret123"`
	Phone     string `json:"phone" example:"+375291234567"`
	FirstName string `json:"first_name" example:"Anna"`
	LastName  string `json:"last_name" example:"Ivanova"`
	Role      string `json:"role" enums:"customer,seller" default:"customer" example:"customer"`
	City      string `json:"city" example:"Минск"`
}

// LoginRequest is the payload for user authentication.
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email" example:"anna@example.com"`
	Password string `json:"password" binding:"required" example:"secret123"`
}

// LoginResponse contains issued tokens and the authenticated user.
type LoginResponse struct {
	AccessToken  string        `json:"access_token" binding:"required"`
	RefreshToken string        `json:"refresh_token" binding:"required"`
	TokenType    string        `json:"token_type" binding:"required" example:"Bearer"`
	ExpiresIn    int64         `json:"expires_in" binding:"required" example:"900"`
	User         *UserResponse `json:"user" binding:"required"`
}

// UserResponse is the public representation of a user.
type UserResponse struct {
	ID        uuid.UUID  `json:"id" format:"uuid" binding:"required"`
	Email     string     `json:"email" binding:"required"`
	Phone     string     `json:"phone"`
	FirstName string     `json:"first_name" binding:"required"`
	LastName  string     `json:"last_name" binding:"required"`
	Role      string     `json:"role" enums:"customer,seller,admin" binding:"required"`
	IsActive  bool       `json:"is_active" binding:"required"`
	AvatarURL *string    `json:"avatar_url,omitempty" example:"/uploads/avatars/6f1c1a52-0f3a-4d54-9a49-0d9f6a0c8e11-1700000000.jpg"` // Полный путь: /uploads/avatars/<uuid>-<timestamp>.<ext>, вне /api/v1
	ShopID    *uuid.UUID `json:"shop_id,omitempty" format:"uuid"`
	CreatedAt time.Time  `json:"created_at" format:"date-time" binding:"required"`
}

// UpdateProfileRequest is the payload for updating profile data.
type UpdateProfileRequest struct {
	FirstName string `json:"first_name" example:"Anna"`
	LastName  string `json:"last_name" example:"Ivanova"`
	Phone     string `json:"phone" example:"+375291234567"`
}

// ChangePasswordRequest is the payload for changing the password.
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required,min=6" minLength:"6"`
}
