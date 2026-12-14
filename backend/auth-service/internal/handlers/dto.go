package handlers

import "github.com/google/uuid"

// ErrorResponse is the unified error body returned by all endpoints.
type ErrorResponse struct {
	Error string `json:"error" example:"invalid request body"`
	Code  int    `json:"code,omitempty" example:"400"`
}

// MessageResponse is a simple response carrying a human-readable message.
type MessageResponse struct {
	Message string `json:"message" binding:"required"`
}

// RefreshRequest is the payload for refreshing tokens.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// RefreshResponse contains a new token pair.
type RefreshResponse struct {
	AccessToken  string `json:"access_token" binding:"required"`
	RefreshToken string `json:"refresh_token" binding:"required"`
	TokenType    string `json:"token_type" binding:"required" example:"Bearer"`
}

// ValidateResponse is returned by the token validation endpoint.
type ValidateResponse struct {
	UserID uuid.UUID `json:"user_id" format:"uuid" binding:"required"`
	Role   string    `json:"role" enums:"customer,seller,admin" binding:"required"`
}

// UpdateShopNameRequest is the payload for changing a shop's name and, optionally, its city.
type UpdateShopNameRequest struct {
	Name string `json:"name" binding:"required" maxLength:"100" example:"Цветочная лавка"`
	// City is optional: when omitted the city stays unchanged, an empty string clears it.
	City *string `json:"city,omitempty" maxLength:"100" example:"Минск"`
}

// UpdateShopNameResponse contains the updated shop name and city.
type UpdateShopNameResponse struct {
	ShopID   uuid.UUID `json:"shop_id" format:"uuid" binding:"required"`
	ShopName string    `json:"shop_name" binding:"required"`
	ShopCity string    `json:"shop_city,omitempty"`
}
