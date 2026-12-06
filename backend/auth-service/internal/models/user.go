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
	ID           uuid.UUID  `json:"id" db:"id"`
	Email        string     `json:"email" db:"email"`
	Phone        string     `json:"phone,omitempty" db:"phone"`
	PasswordHash string     `json:"-" db:"password_hash"`
	FirstName    string     `json:"first_name,omitempty" db:"first_name"`
	LastName     string     `json:"last_name,omitempty" db:"last_name"`
	Role         string     `json:"role" db:"role"`
	IsActive     bool       `json:"is_active" db:"is_active"`
	AvatarURL    *string    `json:"avatar_url,omitempty" db:"avatar_url"`
	ShopID       *uuid.UUID `json:"shop_id,omitempty" db:"shop_id"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at" db:"updated_at"`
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
}

// LoginRequest is the payload for user authentication.
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email" example:"anna@example.com"`
	Password string `json:"password" binding:"required" example:"secret123"`
}

// LoginResponse contains issued tokens and the authenticated user.
type LoginResponse struct {
	AccessToken  string        `json:"access_token"`
	RefreshToken string        `json:"refresh_token"`
	TokenType    string        `json:"token_type" example:"Bearer"`
	ExpiresIn    int64         `json:"expires_in" example:"900"`
	User         *UserResponse `json:"user"`
}

// UserResponse is the public representation of a user.
type UserResponse struct {
	ID        uuid.UUID  `json:"id" format:"uuid"`
	Email     string     `json:"email"`
	Phone     string     `json:"phone"`
	FirstName string     `json:"first_name"`
	LastName  string     `json:"last_name"`
	Role      string     `json:"role" enums:"customer,seller,admin"`
	IsActive  bool       `json:"is_active"`
	AvatarURL *string    `json:"avatar_url,omitempty" example:"/uploads/avatars/photo.png"`
	ShopID    *uuid.UUID `json:"shop_id,omitempty" format:"uuid"`
	CreatedAt time.Time  `json:"created_at"`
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
