package models

import (
	"time"

	"github.com/google/uuid"
)

// Order is a customer order placed in a single shop.
type Order struct {
	ID                uuid.UUID  `json:"id" db:"id" format:"uuid"`
	CustomerID        uuid.UUID  `json:"customer_id" db:"customer_id" format:"uuid"`
	ShopID            uuid.UUID  `json:"shop_id" db:"shop_id" format:"uuid"`
	ShopName          string     `json:"shop_name,omitempty" db:"shop_name"`
	DeliveryAddressID uuid.UUID  `json:"delivery_address_id" db:"delivery_address_id" format:"uuid"`
	PaymentTypeID     int        `json:"payment_type_id" db:"payment_type_id" example:"3"`
	TotalAmount       float64    `json:"total_amount" db:"total_amount" example:"5000"`
	Commission        float64    `json:"commission" db:"commission" example:"500"`
	DeliveryDate      *time.Time `json:"delivery_date" db:"delivery_date" format:"date"`
	DeliveryTime      string     `json:"delivery_time" db:"delivery_time"`
	Comment           string     `json:"comment" db:"comment"`
	CurrentStatus     string     `json:"current_status" db:"current_status" enums:"pending,paid,confirmed,preparing,packing,delivery,delivered,cancelled"`
	CreatedAt         time.Time  `json:"created_at" db:"created_at" format:"date-time"`
	UpdatedAt         time.Time  `json:"updated_at" db:"updated_at" format:"date-time"`
}

// OrderItem is a line of an order. Price is the price at the time of purchase.
type OrderItem struct {
	ID        uuid.UUID `json:"id" db:"id" format:"uuid"`
	OrderID   uuid.UUID `json:"order_id" db:"order_id" format:"uuid"`
	ProductID uuid.UUID `json:"product_id" db:"product_id" format:"uuid"`
	Quantity  int       `json:"quantity" db:"quantity"`
	Price     float64   `json:"price" db:"price"`
	Total     float64   `json:"total" db:"total"`
	Packaging string    `json:"packaging" db:"packaging"`
	CreatedAt time.Time `json:"created_at" db:"created_at" format:"date-time"`
}

// CreateOrderRequest is the payload for placing an order.
// The customer is the authenticated user and the shop is derived from the ordered products.
type CreateOrderRequest struct {
	DeliveryAddressID uuid.UUID          `json:"delivery_address_id" format:"uuid"`
	PaymentTypeID     int                `json:"payment_type_id" example:"3"`
	Comment           string             `json:"comment" maxLength:"500"`
	Items             []OrderItemRequest `json:"items"`
}

// OrderItemRequest is a requested order line.
type OrderItemRequest struct {
	ProductID uuid.UUID `json:"product_id" format:"uuid"`
	Quantity  int       `json:"quantity" minimum:"1" maximum:"99" example:"2"`
}

// UpdateOrderStatusRequest is the payload for moving an order to its next status.
type UpdateOrderStatusRequest struct {
	Status  string `json:"status" enums:"confirmed,preparing,packing,delivery,delivered" example:"confirmed"`
	Comment string `json:"comment" maxLength:"500"`
}

// StatusHistory is a record of an order status change.
type StatusHistory struct {
	ID        uuid.UUID `json:"id" db:"id" format:"uuid"`
	OrderID   uuid.UUID `json:"order_id" db:"order_id" format:"uuid"`
	Status    string    `json:"status" db:"status"`
	ChangedBy string    `json:"changed_by" db:"changed_by"`
	Comment   string    `json:"comment" db:"comment"`
	CreatedAt time.Time `json:"created_at" db:"created_at" format:"date-time"`
}

// OrderResponse is an order with its lines, status history and customer contacts.
type OrderResponse struct {
	Order             Order               `json:"order"`
	Items             []OrderItemWithName `json:"items"`
	Statuses          []StatusHistory     `json:"statuses,omitempty"`
	CustomerFirstName string              `json:"customer_first_name,omitempty"`
	CustomerLastName  string              `json:"customer_last_name,omitempty"`
	CustomerEmail     string              `json:"customer_email,omitempty"`
}

// OrderItemWithName is an order line with the product name.
type OrderItemWithName struct {
	ID          uuid.UUID `json:"id" db:"id" format:"uuid"`
	OrderID     uuid.UUID `json:"order_id" db:"order_id" format:"uuid"`
	ProductID   uuid.UUID `json:"product_id" db:"product_id" format:"uuid"`
	ProductName string    `json:"product_name" db:"product_name"`
	Quantity    int       `json:"quantity" db:"quantity"`
	Price       float64   `json:"price" db:"price"`
	Total       float64   `json:"total" db:"total"`
	Packaging   string    `json:"packaging" db:"packaging"`
	CreatedAt   time.Time `json:"created_at" db:"created_at" format:"date-time"`
}

// OrderItemWithStatus is an order line with product data and the status of its order.
type OrderItemWithStatus struct {
	ID           uuid.UUID  `json:"id" db:"id" format:"uuid"`
	OrderID      uuid.UUID  `json:"order_id" db:"order_id" format:"uuid"`
	ProductID    uuid.UUID  `json:"product_id" db:"product_id" format:"uuid"`
	ProductName  string     `json:"product_name" db:"product_name"`
	ProductPrice float64    `json:"product_price" db:"product_price"`
	Quantity     int        `json:"quantity" db:"quantity"`
	Total        float64    `json:"total" db:"total"`
	OrderStatus  string     `json:"order_status" db:"order_status"`
	ShopID       uuid.UUID  `json:"shop_id" db:"shop_id" format:"uuid"`
	ShopName     string     `json:"shop_name,omitempty" db:"shop_name"`
	DeliveryDate *time.Time `json:"delivery_date" db:"delivery_date" format:"date"`
	DeliveryTime string     `json:"delivery_time" db:"delivery_time"`
	Comment      string     `json:"comment" db:"comment"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at" format:"date-time"`
	UpdatedAt    time.Time  `json:"updated_at" db:"updated_at" format:"date-time"`
}

// OrderWithCustomer is an order with the customer's contacts and ordered product names.
type OrderWithCustomer struct {
	Order
	CustomerFirstName string `json:"customer_first_name"`
	CustomerLastName  string `json:"customer_last_name"`
	CustomerEmail     string `json:"customer_email"`
	ProductNames      string `json:"product_names"`
}

// OrderSummary is the order data other services need; it is served by the internal API.
type OrderSummary struct {
	ID            uuid.UUID `json:"id" format:"uuid"`
	CustomerID    uuid.UUID `json:"customer_id" format:"uuid"`
	ShopID        uuid.UUID `json:"shop_id" format:"uuid"`
	TotalAmount   float64   `json:"total_amount" example:"5000"`
	CurrentStatus string    `json:"current_status" example:"pending"`
}
