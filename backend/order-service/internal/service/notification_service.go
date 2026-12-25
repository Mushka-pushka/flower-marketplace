package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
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

// InboxService gives a user access to their notifications on the site.
type InboxService struct {
	store NotificationStore
}

// NewInboxService creates an InboxService.
func NewInboxService(store NotificationStore) *InboxService {
	return &InboxService{store: store}
}

// List returns the latest notifications of the user.
func (s *InboxService) List(ctx context.Context, userID uuid.UUID) ([]models.Notification, error) {
	notifications, err := s.store.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}
	return notifications, nil
}

// UnreadCount returns how many notifications the user has not read yet.
func (s *InboxService) UnreadCount(ctx context.Context, userID uuid.UUID) (*models.UnreadCount, error) {
	count, err := s.store.CountUnread(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("count notifications: %w", err)
	}
	return &models.UnreadCount{Count: count}, nil
}

// MarkRead marks one notification of the user as read.
func (s *InboxService) MarkRead(ctx context.Context, userID, id uuid.UUID) error {
	err := s.store.MarkRead(ctx, userID, id)
	switch {
	case errors.Is(err, repository.ErrNotificationNotFound):
		return notFound("notification not found")
	case err != nil:
		return fmt.Errorf("mark notification read: %w", err)
	}
	return nil
}

// MarkAllRead marks every notification of the user as read.
func (s *InboxService) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	if err := s.store.MarkAllRead(ctx, userID); err != nil {
		return fmt.Errorf("mark all notifications read: %w", err)
	}
	return nil
}
