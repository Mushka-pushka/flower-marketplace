package handlers

import "github.com/google/uuid"

// ErrorResponse is the unified error body returned by all endpoints.
type ErrorResponse struct {
	Error string `json:"error" example:"invalid request body"`
	Code  int    `json:"code,omitempty" example:"400"`
}

// MessageResponse is a simple response carrying a human-readable message.
type MessageResponse struct {
	Message string `json:"message"`
}

// RefreshRequest is the payload for refreshing tokens.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// RefreshResponse contains a new token pair.
type RefreshResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type" example:"Bearer"`
}

// ValidateResponse is returned by the token validation endpoint.
type ValidateResponse struct {
	UserID uuid.UUID `json:"user_id" format:"uuid"`
	Role   string    `json:"role" enums:"customer,seller,admin"`
}

// UpdateShopNameRequest is the payload for renaming a shop.
type UpdateShopNameRequest struct {
	Name string `json:"name" binding:"required" maxLength:"100" example:"Цветочная лавка"`
}

// UpdateShopNameResponse contains the updated shop name.
type UpdateShopNameResponse struct {
	ShopID   uuid.UUID `json:"shop_id" format:"uuid"`
	ShopName string    `json:"shop_name"`
}
