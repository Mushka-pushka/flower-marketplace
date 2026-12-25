package worker

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
)

// maxEmailAttempts is how many times an email is tried before it goes to the dead letter queue.
const maxEmailAttempts = 3

type deadLetterPublisher interface {
	PublishRaw(ctx context.Context, queue string, body []byte) error
}

// NotificationWorker delivers queued email notifications.
type NotificationWorker struct {
	notifications *service.NotificationService
	url           string
	deadLetters   deadLetterPublisher // optional: without it a failed email returns to the queue
}

// NewNotificationWorker creates a NotificationWorker consuming from the given RabbitMQ URL.
func NewNotificationWorker(notifications *service.NotificationService, url string) *NotificationWorker {
	return &NotificationWorker{notifications: notifications, url: url}
}

// WithDeadLetters sends the emails that could not be delivered to the dead letter queue.
func (w *NotificationWorker) WithDeadLetters(publisher deadLetterPublisher) *NotificationWorker {
	w.deadLetters = publisher
	return w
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

	err := w.send(ctx, &notification)
	if err == nil {
		_ = msg.Ack(false)
		return
	}
	// On shutdown the email stays in the queue and is sent after the restart.
	if ctx.Err() == nil && w.deadLetters != nil {
		dlqErr := w.deadLetters.PublishRaw(ctx, messaging.QueueEmailDLQ, msg.Body)
		if dlqErr == nil {
			slog.Error("email moved to the dead letter queue", "type", notification.Type, "error", err)
			_ = msg.Ack(false)
			return
		}
		slog.Error("publish to the dead letter queue", "error", dlqErr)
		sleep(ctx, retryDelay)
	}
	_ = msg.Nack(false, true)
}

// send tries to deliver the email up to maxEmailAttempts times with a growing pause.
func (w *NotificationWorker) send(ctx context.Context, n *models.EmailNotification) error {
	var err error
	for attempt := 1; attempt <= maxEmailAttempts; attempt++ {
		if err = w.notifications.Send(ctx, n); err == nil {
			return nil
		}
		slog.Warn("send notification failed", "attempt", attempt, "error", err)
		if attempt < maxEmailAttempts {
			sleep(ctx, time.Duration(attempt)*retryDelay)
		}
		if ctx.Err() != nil {
			break
		}
	}
	return err
}
