package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
)

// NotificationService delivers email notifications. Delivery is emulated: the email is logged
// with a masked recipient and without the body.
type NotificationService struct{}

// NewNotificationService creates a NotificationService.
func NewNotificationService() *NotificationService {
	return &NotificationService{}
}

// Send "sends" the email.
func (s *NotificationService) Send(ctx context.Context, n *models.EmailNotification) error {
	slog.InfoContext(ctx, "email sent (emulated)", "to", maskEmail(n.To), "type", n.Type, "subject", n.Subject)
	return nil
}

func maskEmail(email string) string {
	local, domain, ok := strings.Cut(email, "@")
	runes := []rune(local)
	if !ok || len(runes) == 0 {
		return "***"
	}
	return string(runes[:1]) + "***@" + domain
}
