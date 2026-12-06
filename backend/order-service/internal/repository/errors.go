// Package repository contains PostgreSQL data access code of the order service.
package repository

import "errors"

// Errors returned by repositories. The service layer translates them to domain errors.
var (
	ErrOrderNotFound       = errors.New("order not found")
	ErrShopNotFound        = errors.New("seller has no shop")
	ErrAddressNotFound     = errors.New("delivery address not found")
	ErrPaymentTypeNotFound = errors.New("payment type not found")
	ErrStatusConflict      = errors.New("order status does not allow this change")
)
