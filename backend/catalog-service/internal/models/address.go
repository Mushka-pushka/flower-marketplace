// Package models contains domain entities and request/response DTOs of the catalog service.
package models

import (
	"time"

	"github.com/google/uuid"
)

// DeliveryAddress is a saved delivery address of a user.
type DeliveryAddress struct {
	ID        uuid.UUID `json:"id" db:"id" format:"uuid" binding:"required"`
	UserID    uuid.UUID `json:"user_id" db:"user_id" format:"uuid" binding:"required"`
	Name      string    `json:"name" db:"name" example:"Дом" binding:"required"`
	Address   string    `json:"address" db:"address" example:"г. Гомель, ул. Советская, 10, кв. 5" binding:"required"`
	Entrance  string    `json:"entrance,omitempty" db:"entrance"`
	Floor     string    `json:"floor,omitempty" db:"floor"`
	Intercom  string    `json:"intercom,omitempty" db:"intercom"`
	Comment   string    `json:"comment,omitempty" db:"comment"`
	IsDefault bool      `json:"is_default" db:"is_default" binding:"required"`
	CreatedAt time.Time `json:"created_at" db:"created_at" format:"date-time" binding:"required"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at" format:"date-time" binding:"required"`
}

// CreateAddressRequest is the payload for creating an address.
// The owner is always the authenticated user.
type CreateAddressRequest struct {
	Name      string `json:"name" binding:"required" maxLength:"100" example:"Дом"`
	Address   string `json:"address" binding:"required" maxLength:"255" example:"г. Гомель, ул. Советская, 10, кв. 5"`
	Entrance  string `json:"entrance" maxLength:"10"`
	Floor     string `json:"floor" maxLength:"10"`
	Intercom  string `json:"intercom" maxLength:"20"`
	Comment   string `json:"comment" maxLength:"255"`
	IsDefault bool   `json:"is_default"`
}

// UpdateAddressRequest is the payload for replacing an address (PUT semantics: all fields are replaced).
type UpdateAddressRequest struct {
	Name      string `json:"name" binding:"required" maxLength:"100"`
	Address   string `json:"address" binding:"required" maxLength:"255"`
	Entrance  string `json:"entrance" maxLength:"10"`
	Floor     string `json:"floor" maxLength:"10"`
	Intercom  string `json:"intercom" maxLength:"20"`
	Comment   string `json:"comment" maxLength:"255"`
	IsDefault bool   `json:"is_default"`
}
