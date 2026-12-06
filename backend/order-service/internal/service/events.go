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

func (s *OrderService) publishCreated(ctx context.Context, order *models.Order) {
	s.publish(ctx, messaging.QueueOrderCreated, messaging.OrderEvent{
		Event:      messaging.EventOrderCreated,
		OrderID:    order.ID.String(),
		CustomerID: order.CustomerID.String(),
		Total:      order.TotalAmount,
		Commission: order.Commission,
		Status:     order.CurrentStatus,
		Timestamp:  time.Now().Unix(),
	})
}

func (s *OrderService) publishCancelled(ctx context.Context, order *models.Order) {
	s.publish(ctx, messaging.QueueOrderCancelled, messaging.OrderEvent{
		Event:     messaging.EventOrderCancelled,
		OrderID:   order.ID.String(),
		Timestamp: time.Now().Unix(),
	})
}

func (s *OrderService) publishStatus(ctx context.Context, orderID uuid.UUID, status string) {
	s.publish(ctx, messaging.QueueOrderStatusChanged, messaging.OrderEvent{
		Event:     messaging.EventOrderStatusChanged,
		OrderID:   orderID.String(),
		Status:    status,
		Timestamp: time.Now().Unix(),
	})
}

func (s *OrderService) publish(ctx context.Context, queue string, event any) {
	ctx, cancel := sideEffectContext(ctx)
	defer cancel()
	if err := s.events.Publish(ctx, queue, event); err != nil {
		slog.ErrorContext(ctx, "publish event", "queue", queue, "error", err)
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
