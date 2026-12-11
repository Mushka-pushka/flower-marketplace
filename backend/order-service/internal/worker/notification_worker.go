package worker

import (
	"context"
	"encoding/json"
	"log/slog"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
)

// NotificationWorker delivers queued email notifications.
type NotificationWorker struct {
	notifications *service.NotificationService
	url           string
}

// NewNotificationWorker creates a NotificationWorker consuming from the given RabbitMQ URL.
func NewNotificationWorker(notifications *service.NotificationService, url string) *NotificationWorker {
	return &NotificationWorker{notifications: notifications, url: url}
}

// Run consumes email notifications until ctx is cancelled, reconnecting to RabbitMQ as needed.
func (w *NotificationWorker) Run(ctx context.Context) error {
	return messaging.RunConsumer(ctx, w.url, messaging.QueueEmail, prefetchCount, w.handle)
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
