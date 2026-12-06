// Package repository contains PostgreSQL data access code.
package repository

import "errors"

// Errors returned by repositories. Services translate them to domain errors.
var (
	ErrUserNotFound = errors.New("user not found")
	ErrShopNotFound = errors.New("shop not found")
	ErrEmailExists  = errors.New("email already exists")
	ErrPhoneExists  = errors.New("phone already exists")
)
