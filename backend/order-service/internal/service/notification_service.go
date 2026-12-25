package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
)

const smtpTimeout = 10 * time.Second

// SMTPSettings describes the mail server. An empty Host turns real delivery off.
type SMTPSettings struct {
	Host     string
	Port     string
	User     string
	Password string
	From     string
}

// NotificationService delivers email notifications. Without a mail server the delivery
// is emulated: the email is logged with a masked recipient and without the body.
type NotificationService struct {
	smtp SMTPSettings
}

// NewNotificationService creates a NotificationService.
func NewNotificationService() *NotificationService {
	return &NotificationService{}
}

// WithSMTP turns on real delivery through the mail server.
func (s *NotificationService) WithSMTP(settings SMTPSettings) *NotificationService {
	s.smtp = settings
	return s
}

// Send delivers the email.
func (s *NotificationService) Send(ctx context.Context, n *models.EmailNotification) error {
	if s.smtp.Host == "" {
		slog.InfoContext(ctx, "email sent (emulated)", "to", maskEmail(n.To), "type", n.Type, "subject", n.Subject)
		return nil
	}
	if err := s.sendSMTP(ctx, n); err != nil {
		return fmt.Errorf("send email: %w", err)
	}
	slog.InfoContext(ctx, "email sent", "to", maskEmail(n.To), "type", n.Type, "subject", n.Subject)
	return nil
}

// sendSMTP talks to the mail server. The whole exchange is limited by smtpTimeout,
// so a server that stopped answering does not block the worker.
func (s *NotificationService) sendSMTP(ctx context.Context, n *models.EmailNotification) error {
	from, err := mail.ParseAddress(s.smtp.From)
	if err != nil {
		return fmt.Errorf("parse sender: %w", err)
	}
	to, err := mail.ParseAddress(n.To)
	if err != nil {
		return fmt.Errorf("parse recipient: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()

	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(s.smtp.Host, s.smtp.Port))
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("set deadline: %w", err)
	}

	client, err := smtp.NewClient(conn, s.smtp.Host)
	if err != nil {
		return fmt.Errorf("greeting: %w", err)
	}
	defer client.Close()

	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: s.smtp.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("start TLS: %w", err)
		}
	}
	if s.smtp.User != "" {
		if err := client.Auth(smtp.PlainAuth("", s.smtp.User, s.smtp.Password, s.smtp.Host)); err != nil {
			return fmt.Errorf("authenticate: %w", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("set sender: %w", err)
	}
	if err := client.Rcpt(to.Address); err != nil {
		return fmt.Errorf("set recipient: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("start message: %w", err)
	}
	if _, err := w.Write(buildEmail(from, to, n)); err != nil {
		return fmt.Errorf("write message: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("finish message: %w", err)
	}
	// The server has already accepted the email: an error on goodbye must not send it twice.
	_ = client.Quit()
	return nil
}

// buildEmail makes a plain text message; the encodings keep Russian text readable.
func buildEmail(from, to *mail.Address, n *models.EmailNotification) []byte {
	var msg bytes.Buffer
	fmt.Fprintf(&msg, "From: %s\r\n", from)
	fmt.Fprintf(&msg, "To: %s\r\n", to)
	fmt.Fprintf(&msg, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", n.Subject))
	fmt.Fprintf(&msg, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	msg.WriteString("MIME-Version: 1.0\r\n")
	msg.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	msg.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")

	body := quotedprintable.NewWriter(&msg)
	_, _ = body.Write([]byte(n.Body)) // writing to a bytes.Buffer cannot fail
	_ = body.Close()
	return msg.Bytes()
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
