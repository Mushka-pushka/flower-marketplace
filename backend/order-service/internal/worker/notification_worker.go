package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
)

// NotificationWorker delivers queued email notifications.
type NotificationWorker struct {
	notifications *service.NotificationService
	ch            *amqp.Channel
}

// NewNotificationWorker creates a NotificationWorker consuming from the given channel.
func NewNotificationWorker(notifications *service.NotificationService, ch *amqp.Channel) *NotificationWorker {
	return &NotificationWorker{notifications: notifications, ch: ch}
}

// Run consumes email notifications until ctx is cancelled or the channel closes.
func (w *NotificationWorker) Run(ctx context.Context) error {
	if err := w.ch.Qos(prefetchCount, 0, false); err != nil {
		return fmt.Errorf("set qos: %w", err)
	}
	msgs, err := w.ch.Consume(messaging.QueueEmail, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", messaging.QueueEmail, err)
	}
	slog.Info("notification worker started", "queue", messaging.QueueEmail)

	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-msgs:
			if !ok {
				return errors.New("notification consumer channel closed")
			}
			w.handle(ctx, msg)
		}
	}
}

func (w *NotificationWorker) handle(ctx context.Context, msg amqp.Delivery) {
	var notification models.EmailNotification
	if err := json.Unmarshal(msg.Body, &notification); err != nil {
		slog.Warn("drop malformed notification", "error", err)
		_ = msg.Nack(false, false)
		return
	}
	if err := w.notifications.Send(ctx, &notification); err != nil {
		slog.Error("send notification, will retry", "error", err)
		sleep(ctx, retryDelay)
		_ = msg.Nack(false, true)
		return
	}
	_ = msg.Ack(false)
}
