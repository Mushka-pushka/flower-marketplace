// Package worker contains RabbitMQ consumers of the order service.
package worker

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
)

const (
	prefetchCount = 10
	retryDelay    = 2 * time.Second
)

// PaymentWorker applies successful payments reported by the payment service to orders.
type PaymentWorker struct {
	orders *service.OrderService
	url    string
}

// NewPaymentWorker creates a PaymentWorker consuming from the given RabbitMQ URL.
func NewPaymentWorker(orders *service.OrderService, url string) *PaymentWorker {
	return &PaymentWorker{orders: orders, url: url}
}

// Run consumes payment events until ctx is cancelled, reconnecting to RabbitMQ as needed.
func (w *PaymentWorker) Run(ctx context.Context) error {
	return messaging.RunConsumer(ctx, w.url, messaging.QueuePaymentCompleted, prefetchCount, w.handle)
}

func (w *PaymentWorker) handle(ctx context.Context, msg amqp.Delivery) {
	var event struct {
		OrderID string `json:"order_id"`
	}
	orderID, err := uuid.Parse("")
	if jsonErr := json.Unmarshal(msg.Body, &event); jsonErr == nil {
		orderID, err = uuid.Parse(event.OrderID)
	} else {
		err = jsonErr
	}
	if err != nil {
		slog.Warn("drop malformed payment event", "error", err)
		_ = msg.Nack(false, false)
		return
	}

	err = w.orders.MarkPaid(ctx, orderID)
	if err == nil {
		slog.Info("order marked as paid", "order_id", orderID)
		_ = msg.Ack(false)
		return
	}

	// A missing order or a status that cannot become "paid" will not change by retrying.
	if kind, ok := service.KindOf(err); ok && (kind == service.KindNotFound || kind == service.KindConflict) {
		slog.Warn("payment event not applied", "order_id", orderID, "reason", err.Error())
		_ = msg.Ack(false)
		return
	}

	slog.Error("apply payment event, will retry", "order_id", orderID, "error", err)
	sleep(ctx, retryDelay)
	_ = msg.Nack(false, true)
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
}
