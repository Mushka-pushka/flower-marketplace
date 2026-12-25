package models

import (
	"time"

	"github.com/google/uuid"
)

// Order is a customer order placed in a single shop.
type Order struct {
	ID                uuid.UUID  `json:"id" db:"id" format:"uuid" binding:"required"`
	CustomerID        uuid.UUID  `json:"customer_id" db:"customer_id" format:"uuid" binding:"required"`
	ShopID            uuid.UUID  `json:"shop_id" db:"shop_id" format:"uuid" binding:"required"`
	ShopName          string     `json:"shop_name,omitempty" db:"shop_name"`
	DeliveryAddressID uuid.UUID  `json:"delivery_address_id" db:"delivery_address_id" format:"uuid" binding:"required"`
	PaymentTypeID     int        `json:"payment_type_id" db:"payment_type_id" example:"3" binding:"required"`
	TotalAmount       float64    `json:"total_amount" db:"total_amount" example:"5000" binding:"required"` // Сумма заказа в белорусских рублях
	Commission        float64    `json:"commission" db:"commission" example:"500" binding:"required"`      // Комиссия платформы в белорусских рублях
	DeliveryDate      *time.Time `json:"delivery_date" db:"delivery_date" format:"date"`
	DeliveryTime      string     `json:"delivery_time" db:"delivery_time"`
	Comment           string     `json:"comment" db:"comment"`
	CurrentStatus     string     `json:"current_status" db:"current_status" enums:"pending,paid,confirmed,preparing,packing,delivery,delivered,cancelled" binding:"required"`
	CreatedAt         time.Time  `json:"created_at" db:"created_at" format:"date-time" binding:"required"`
	UpdatedAt         time.Time  `json:"updated_at" db:"updated_at" format:"date-time" binding:"required"`
}

// OrderItem is a line of an order. Price is the price at the time of purchase.
type OrderItem struct {
	ID        uuid.UUID `json:"id" db:"id" format:"uuid" binding:"required"`
	OrderID   uuid.UUID `json:"order_id" db:"order_id" format:"uuid" binding:"required"`
	ProductID uuid.UUID `json:"product_id" db:"product_id" format:"uuid" binding:"required"`
	Quantity  int       `json:"quantity" db:"quantity" binding:"required"`
	Price     float64   `json:"price" db:"price" binding:"required"` // Цена за единицу в белорусских рублях
	Total     float64   `json:"total" db:"total" binding:"required"` // Стоимость позиции в белорусских рублях
	Packaging string    `json:"packaging" db:"packaging"`
	CreatedAt time.Time `json:"created_at" db:"created_at" format:"date-time" binding:"required"`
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
	ID        uuid.UUID `json:"id" db:"id" format:"uuid" binding:"required"`
	OrderID   uuid.UUID `json:"order_id" db:"order_id" format:"uuid" binding:"required"`
	Status    string    `json:"status" db:"status" binding:"required"`
	ChangedBy string    `json:"changed_by" db:"changed_by" binding:"required"`
	Comment   string    `json:"comment" db:"comment"`
	CreatedAt time.Time `json:"created_at" db:"created_at" format:"date-time" binding:"required"`
}

// OrderResponse is an order with its lines, status history and customer contacts.
type OrderResponse struct {
	Order             Order                `json:"order" binding:"required"`
	Items             []OrderItemWithName  `json:"items" binding:"required"`
	Statuses          []StatusHistory      `json:"statuses,omitempty"`
	CustomerFirstName string               `json:"customer_first_name,omitempty"`
	CustomerLastName  string               `json:"customer_last_name,omitempty"`
	CustomerEmail     string               `json:"customer_email,omitempty"`
	CustomerPhone     string               `json:"customer_phone,omitempty"`
	DeliveryAddress   *DeliveryAddressInfo `json:"delivery_address,omitempty"`
}

// OrderItemWithName is an order line with the product name.
type OrderItemWithName struct {
	ID          uuid.UUID `json:"id" db:"id" format:"uuid" binding:"required"`
	OrderID     uuid.UUID `json:"order_id" db:"order_id" format:"uuid" binding:"required"`
	ProductID   uuid.UUID `json:"product_id" db:"product_id" format:"uuid" binding:"required"`
	ProductName string    `json:"product_name" db:"product_name" binding:"required"`
	Quantity    int       `json:"quantity" db:"quantity" binding:"required"`
	Price       float64   `json:"price" db:"price" binding:"required"` // Цена за единицу в белорусских рублях
	Total       float64   `json:"total" db:"total" binding:"required"` // Стоимость позиции в белорусских рублях
	Packaging   string    `json:"packaging" db:"packaging"`
	CreatedAt   time.Time `json:"created_at" db:"created_at" format:"date-time" binding:"required"`
}

// OrderItemWithStatus is an order line with product data and the status of its order.
type OrderItemWithStatus struct {
	ID           uuid.UUID  `json:"id" db:"id" format:"uuid" binding:"required"`
	OrderID      uuid.UUID  `json:"order_id" db:"order_id" format:"uuid" binding:"required"`
	ProductID    uuid.UUID  `json:"product_id" db:"product_id" format:"uuid" binding:"required"`
	ProductName  string     `json:"product_name" db:"product_name" binding:"required"`
	ProductPrice float64    `json:"product_price" db:"product_price" binding:"required"` // Цена в белорусских рублях
	Quantity     int        `json:"quantity" db:"quantity" binding:"required"`
	Total        float64    `json:"total" db:"total" binding:"required"` // Стоимость в белорусских рублях
	OrderStatus  string     `json:"order_status" db:"order_status" binding:"required"`
	ShopID       uuid.UUID  `json:"shop_id" db:"shop_id" format:"uuid" binding:"required"`
	ShopName     string     `json:"shop_name,omitempty" db:"shop_name"`
	DeliveryDate *time.Time `json:"delivery_date" db:"delivery_date" format:"date"`
	DeliveryTime string     `json:"delivery_time" db:"delivery_time"`
	Comment      string     `json:"comment" db:"comment"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at" format:"date-time" binding:"required"`
	UpdatedAt    time.Time  `json:"updated_at" db:"updated_at" format:"date-time" binding:"required"`
}

// OrderWithCustomer is an order with the customer's contacts and ordered product names.
type OrderWithCustomer struct {
	Order
	CustomerFirstName string `json:"customer_first_name"`
	CustomerLastName  string `json:"customer_last_name"`
	CustomerEmail     string `json:"customer_email"`
	CustomerPhone     string `json:"customer_phone"`
	DeliveryAddress   string `json:"delivery_address"`
	ProductNames      string `json:"product_names"`
}

// OrderSummary is the order data other services need; it is served by the internal API.
type OrderSummary struct {
	ID            uuid.UUID `json:"id" format:"uuid" binding:"required"`
	CustomerID    uuid.UUID `json:"customer_id" format:"uuid" binding:"required"`
	ShopID        uuid.UUID `json:"shop_id" format:"uuid" binding:"required"`
	TotalAmount   float64   `json:"total_amount" example:"5000" binding:"required"` // Сумма в белорусских рублях
	CurrentStatus string    `json:"current_status" example:"pending" binding:"required"`
}

// DeliveryAddressInfo is the delivery address of an order, shown to the customer and the shop.
type DeliveryAddressInfo struct {
	Address  string `json:"address" binding:"required"`
	Entrance string `json:"entrance,omitempty"`
	Floor    string `json:"floor,omitempty"`
	Intercom string `json:"intercom,omitempty"`
	Comment  string `json:"comment,omitempty"`
}
