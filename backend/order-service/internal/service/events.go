package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
)

var statusLabels = map[string]string{
	models.StatusPending:   "ожидает оплаты",
	models.StatusPaid:      "оплачен",
	models.StatusConfirmed: "подтверждён продавцом",
	models.StatusPreparing: "готовится",
	models.StatusPacking:   "упаковывается",
	models.StatusDelivery:  "передан в доставку",
	models.StatusDelivered: "доставлен",
	models.StatusCancelled: "отменён",
}

func sideEffectContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), sideEffectTimeout)
}

func createdEvent(order *models.Order) repository.OutboxMessage {
	return repository.OutboxMessage{
		Queue: messaging.QueueOrderCreated,
		Event: messaging.OrderEvent{
			Event:      messaging.EventOrderCreated,
			OrderID:    order.ID.String(),
			CustomerID: order.CustomerID.String(),
			Total:      order.TotalAmount,
			Commission: order.Commission,
			Status:     order.CurrentStatus,
			Timestamp:  time.Now().Unix(),
		},
	}
}

func cancelledEvent(orderID uuid.UUID) repository.OutboxMessage {
	return repository.OutboxMessage{
		Queue: messaging.QueueOrderCancelled,
		Event: messaging.OrderEvent{
			Event:     messaging.EventOrderCancelled,
			OrderID:   orderID.String(),
			Timestamp: time.Now().Unix(),
		},
	}
}

// notifyCustomer queues an email about the order status for the customer.
func (s *OrderService) notifyCustomer(ctx context.Context, customerID, orderID uuid.UUID, status, eventType string) {
	ctx, cancel := sideEffectContext(ctx)
	defer cancel()

	customer, err := s.orders.GetCustomer(ctx, customerID)
	if err != nil {
		slog.WarnContext(ctx, "load customer for notification", "order_id", orderID, "error", err)
		return
	}
	name := strings.TrimSpace(customer.FirstName + " " + customer.LastName)
	if name == "" {
		name = "покупатель"
	}
	number := orderID.String()[:8]

	err = s.events.Publish(ctx, messaging.QueueEmail, models.EmailNotification{
		To:      customer.Email,
		Subject: fmt.Sprintf("Заказ №%s: %s", number, statusLabels[status]),
		Body: fmt.Sprintf("Здравствуйте, %s!\n\nСтатус вашего заказа №%s: %s.\n\nСпасибо, что выбираете наш маркетплейс!",
			name, number, statusLabels[status]),
		Type: eventType,
	})
	if err != nil {
		slog.WarnContext(ctx, "queue email notification", "order_id", orderID, "error", err)
	}
}

// Texts of the notifications shown on the site.

func shortNumber(orderID uuid.UUID) string { return orderID.String()[:8] }

func siteNotification(orderID uuid.UUID, kind, title, message string) *models.Notification {
	return &models.Notification{OrderID: orderID, Type: kind, Title: title, Message: message}
}

// For the seller.

func newOrderNotification(order *models.Order) *models.Notification {
	return siteNotification(order.ID, models.NotificationOrderCreated, "Новый заказ",
		fmt.Sprintf("Поступил заказ №%s на сумму %.2f BYN.", shortNumber(order.ID), order.TotalAmount))
}

func paidNotification(orderID uuid.UUID) *models.Notification {
	return siteNotification(orderID, models.NotificationOrderPaid, "Заказ оплачен",
		fmt.Sprintf("Покупатель оплатил заказ №%s.", shortNumber(orderID)))
}

func cancelledByCustomerNotification(orderID uuid.UUID) *models.Notification {
	return siteNotification(orderID, models.NotificationOrderCancelled, "Заказ отменён",
		fmt.Sprintf("Покупатель отменил заказ №%s.", shortNumber(orderID)))
}

func expiredNotification(orderID uuid.UUID) *models.Notification {
	return siteNotification(orderID, models.NotificationOrderCancelled, "Заказ отменён",
		fmt.Sprintf("Заказ №%s отменён автоматически: не оплачен вовремя.", shortNumber(orderID)))
}

// For the customer.

func statusNotification(orderID uuid.UUID, status string) *models.Notification {
	return siteNotification(orderID, models.NotificationOrderStatusChanged, "Статус заказа изменён",
		fmt.Sprintf("Заказ №%s: %s.", shortNumber(orderID), statusLabels[status]))
}

func cancelledBySellerNotification(orderID uuid.UUID) *models.Notification {
	return siteNotification(orderID, models.NotificationOrderCancelled, "Заказ отменён",
		fmt.Sprintf("Продавец отменил заказ №%s.", shortNumber(orderID)))
}

// notifyShop saves a notification for the seller of the shop. A failure does not
// affect the order, which is already stored, so it is only logged.
func (s *OrderService) notifyShop(ctx context.Context, shopID uuid.UUID, n *models.Notification) {
	if s.notifications == nil {
		return
	}
	ctx, cancel := sideEffectContext(ctx)
	defer cancel()

	if err := s.notifications.CreateForShop(ctx, shopID, n); err != nil {
		slog.WarnContext(ctx, "save seller notification", "order_id", n.OrderID, "error", err)
	}
}

// notifyUser saves a notification for the user; a failure is only logged.
func (s *OrderService) notifyUser(ctx context.Context, userID uuid.UUID, n *models.Notification) {
	if s.notifications == nil {
		return
	}
	ctx, cancel := sideEffectContext(ctx)
	defer cancel()

	n.UserID = userID
	if err := s.notifications.Create(ctx, n); err != nil {
		slog.WarnContext(ctx, "save customer notification", "order_id", n.OrderID, "error", err)
	}
}
