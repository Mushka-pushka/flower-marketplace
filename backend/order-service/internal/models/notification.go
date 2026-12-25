package models

import (
	"time"

	"github.com/google/uuid"
)

// EmailNotification — структура для email-уведомления
type EmailNotification struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
	Type    string `json:"type"` // order_created, order_status_changed, order_delivered
}

// Типы уведомлений на сайте.
const (
	NotificationOrderCreated       = "order_created"
	NotificationOrderPaid          = "order_paid"
	NotificationOrderCancelled     = "order_cancelled"
	NotificationOrderStatusChanged = "order_status_changed"
)

// Notification — уведомление о заказе, которое пользователь видит на сайте.
type Notification struct {
	ID        uuid.UUID  `json:"id" db:"id" format:"uuid" binding:"required"`
	UserID    uuid.UUID  `json:"-" db:"user_id"` // получатель; клиенту не отдаётся
	OrderID   uuid.UUID  `json:"order_id" db:"order_id" format:"uuid" binding:"required"`
	Type      string     `json:"type" db:"type" enums:"order_created,order_paid,order_cancelled,order_status_changed" binding:"required"`
	Title     string     `json:"title" db:"title" binding:"required"`
	Message   string     `json:"message" db:"message" binding:"required"`
	ReadAt    *time.Time `json:"read_at" db:"read_at" format:"date-time"` // null, пока не прочитано
	CreatedAt time.Time  `json:"created_at" db:"created_at" format:"date-time" binding:"required"`
}

// UnreadCount — ответ со счётчиком непрочитанных уведомлений.
type UnreadCount struct {
	Count int `json:"count" binding:"required"`
}
