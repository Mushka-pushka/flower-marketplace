// Package models contains the data types of the payment service.
package models

import (
	"time"

	"github.com/google/uuid"
)

// Payment statuses.
const (
	StatusPending   = "pending"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
	StatusRefunded  = "refunded"
)

// Payment methods.
const (
	MethodCard = "card"
	MethodCash = "cash"
)

// CurrencyRUB is the only supported currency.
const CurrencyRUB = "RUB"

// Payment is a payment for an order. Card numbers are never stored: only the brand and the last digits.
type Payment struct {
	ID             uuid.UUID  `json:"id" format:"uuid" validate:"required"`
	OrderID        uuid.UUID  `json:"order_id" format:"uuid" validate:"required"`
	CustomerID     uuid.UUID  `json:"customer_id" format:"uuid" validate:"required"`
	Amount         float64    `json:"amount" validate:"required" example:"5000"`
	Currency       string     `json:"currency" validate:"required" example:"RUB"`
	Status         string     `json:"status" validate:"required" enums:"pending,completed,failed,cancelled,refunded"`
	PaymentMethod  string     `json:"payment_method" validate:"required" enums:"card,cash"`
	Provider       string     `json:"provider" validate:"required" example:"sandbox"`
	TransactionID  string     `json:"transaction_id,omitempty" example:"txn_sbx_9f2c4a1b7d3e"`
	CardBrand      string     `json:"card_brand,omitempty" example:"visa"`
	CardLast4      string     `json:"card_last4,omitempty" example:"4242"`
	FailureCode    string     `json:"failure_code,omitempty" example:"insufficient_funds"`
	FailureMessage string     `json:"failure_message,omitempty"`
	Attempts       int        `json:"attempts" validate:"required"`
	PaymentURL     string     `json:"payment_url,omitempty" example:"/payment/checkout/6f1c1a52-0f3a-4d54-9a49-0d9f6a0c8e11"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty" format:"date-time"`
	CompletedAt    *time.Time `json:"completed_at,omitempty" format:"date-time"`
	RefundedAt     *time.Time `json:"refunded_at,omitempty" format:"date-time"`
	CreatedAt      time.Time  `json:"created_at" format:"date-time" validate:"required"`
	UpdatedAt      time.Time  `json:"updated_at" format:"date-time" validate:"required"`
}

// CreatePaymentRequest is the payload for starting a payment. The amount is taken from the order.
type CreatePaymentRequest struct {
	OrderID       uuid.UUID `json:"order_id" format:"uuid" validate:"required"`
	PaymentMethod string    `json:"payment_method" validate:"required" enums:"card,cash" example:"card"`
}

// PayRequest carries the card details for a payment. They are sent to the gateway and never stored.
type PayRequest struct {
	CardNumber     string `json:"card_number" validate:"required" example:"4242 4242 4242 4242"`
	ExpMonth       int    `json:"exp_month" validate:"required" minimum:"1" maximum:"12" example:"12"`
	ExpYear        int    `json:"exp_year" validate:"required" example:"2030"`
	CVC            string `json:"cvc" validate:"required" example:"123"`
	CardholderName string `json:"cardholder_name,omitempty" example:"IVAN PETROV"`
}
