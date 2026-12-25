package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
)

// maxNotifications — сколько последних уведомлений отдаётся в списке.
const maxNotifications = 50

// ErrNotificationNotFound — уведомления нет или оно принадлежит другому пользователю.
var ErrNotificationNotFound = errors.New("notification not found")

// NotificationRepository stores the notifications shown on the site.
type NotificationRepository struct {
	db *pgxpool.Pool
}

// NewNotificationRepository creates a NotificationRepository.
func NewNotificationRepository(db *pgxpool.Pool) *NotificationRepository {
	return &NotificationRepository{db: db}
}

// Create saves a notification for the user n.UserID.
func (r *NotificationRepository) Create(ctx context.Context, n *models.Notification) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO notifications (user_id, order_id, type, title, message)
		VALUES ($1, $2, $3, $4, $5)`,
		n.UserID, n.OrderID, n.Type, n.Title, n.Message)
	if err != nil {
		return fmt.Errorf("insert notification: %w", err)
	}
	return nil
}

// CreateForShop saves a notification for the seller who owns the shop. n.UserID is ignored.
func (r *NotificationRepository) CreateForShop(ctx context.Context, shopID uuid.UUID, n *models.Notification) error {
	tag, err := r.db.Exec(ctx, `
		INSERT INTO notifications (user_id, order_id, type, title, message)
		SELECT seller_id, $2, $3, $4, $5 FROM shops WHERE id = $1`,
		shopID, n.OrderID, n.Type, n.Title, n.Message)
	if err != nil {
		return fmt.Errorf("insert shop notification: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrShopNotFound
	}
	return nil
}

// List returns the user's latest notifications, newest first.
func (r *NotificationRepository) List(ctx context.Context, userID uuid.UUID) ([]models.Notification, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, user_id, order_id, type, title, message, read_at, created_at
		FROM notifications
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2`, userID, maxNotifications)
	if err != nil {
		return nil, fmt.Errorf("query notifications: %w", err)
	}
	defer rows.Close()

	notifications := make([]models.Notification, 0)
	for rows.Next() {
		var n models.Notification
		if err := rows.Scan(&n.ID, &n.UserID, &n.OrderID, &n.Type, &n.Title, &n.Message,
			&n.ReadAt, &n.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan notification: %w", err)
		}
		notifications = append(notifications, n)
	}
	return notifications, rows.Err()
}

// CountUnread returns the number of the user's unread notifications.
func (r *NotificationRepository) CountUnread(ctx context.Context, userID uuid.UUID) (int, error) {
	var count int
	err := r.db.QueryRow(ctx,
		`SELECT count(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count unread notifications: %w", err)
	}
	return count, nil
}

// MarkRead marks one notification of the user as read. A repeated call keeps the first read time.
func (r *NotificationRepository) MarkRead(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx,
		`UPDATE notifications SET read_at = COALESCE(read_at, now()) WHERE id = $1 AND user_id = $2`,
		id, userID)
	if err != nil {
		return fmt.Errorf("mark notification read: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotificationNotFound
	}
	return nil
}

// MarkAllRead marks all unread notifications of the user as read.
func (r *NotificationRepository) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE notifications SET read_at = now() WHERE user_id = $1 AND read_at IS NULL`, userID)
	if err != nil {
		return fmt.Errorf("mark all notifications read: %w", err)
	}
	return nil
}
