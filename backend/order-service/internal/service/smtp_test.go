package service

import (
	"context"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
)

// fakeSMTP is a mail server for one connection. replies replaces the answer to a command,
// for example "RCPT": "550 no such user".
type fakeSMTP struct {
	replies  map[string]string
	commands []string
	data     string
	done     chan struct{}
}

func startFakeSMTP(t *testing.T, replies map[string]string) (*fakeSMTP, SMTPSettings) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	server := &fakeSMTP{replies: replies, done: make(chan struct{})}
	go func() {
		defer close(server.done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		server.serve(textproto.NewConn(conn))
	}()

	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split address: %v", err)
	}
	return server, SMTPSettings{Host: host, Port: port, From: "no-reply@flowmarket.local"}
}

func (f *fakeSMTP) reply(conn *textproto.Conn, command, fallback string) string {
	answer, ok := f.replies[command]
	if !ok {
		answer = fallback
	}
	_ = conn.PrintfLine("%s", answer)
	return answer
}

func (f *fakeSMTP) serve(conn *textproto.Conn) {
	f.reply(conn, "GREETING", "220 localhost ready")
	for {
		line, err := conn.ReadLine()
		if err != nil {
			return
		}
		f.commands = append(f.commands, line)
		command, _, _ := strings.Cut(strings.ToUpper(line), " ")
		switch command {
		case "EHLO":
			f.reply(conn, command, "250-localhost\r\n250 AUTH PLAIN")
		case "AUTH":
			f.reply(conn, command, "235 authenticated")
		case "DATA":
			if !strings.HasPrefix(f.reply(conn, command, "354 go ahead"), "354") {
				continue
			}
			data, err := io.ReadAll(conn.DotReader())
			if err != nil {
				return
			}
			f.data = string(data)
			f.reply(conn, "END", "250 accepted")
		case "QUIT":
			f.reply(conn, command, "221 bye")
			return
		default:
			f.reply(conn, command, "250 ok")
		}
	}
}

func testEmail() *models.EmailNotification {
	return &models.EmailNotification{
		To: "anna@example.com", Type: "order_created",
		Subject: "Заказ оформлен", Body: "Ваш букет уже собирают.",
	}
}

func TestSendSMTP(t *testing.T) {
	server, settings := startFakeSMTP(t, nil)
	settings.User, settings.Password = "mailer", "secret"

	if err := NewNotificationService().WithSMTP(settings).Send(context.Background(), testEmail()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	<-server.done

	commands := strings.Join(server.commands, "\n")
	for _, want := range []string{"AUTH PLAIN", "MAIL FROM:<no-reply@flowmarket.local>", "RCPT TO:<anna@example.com>", "QUIT"} {
		if !strings.Contains(commands, want) {
			t.Errorf("command %q not sent, got:\n%s", want, commands)
		}
	}

	message, err := mail.ReadMessage(strings.NewReader(server.data))
	if err != nil {
		t.Fatalf("read message: %v", err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	if err != nil || subject != "Заказ оформлен" {
		t.Errorf("subject = %q, error %v", subject, err)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
	if err != nil || strings.TrimSpace(string(body)) != "Ваш букет уже собирают." {
		t.Errorf("body = %q, error %v", body, err)
	}
}

func TestSendSMTPServerErrors(t *testing.T) {
	tests := []struct {
		name    string
		replies map[string]string
		user    string
		want    string
	}{
		{name: "greeting", replies: map[string]string{"GREETING": "554 busy"}, want: "greeting"},
		{name: "start TLS", replies: map[string]string{"EHLO": "250-localhost\r\n250 STARTTLS", "STARTTLS": "454 not available"}, want: "start TLS"},
		{name: "authentication", replies: map[string]string{"AUTH": "535 wrong password"}, user: "mailer", want: "authenticate"},
		{name: "sender", replies: map[string]string{"MAIL": "550 rejected"}, want: "set sender"},
		{name: "recipient", replies: map[string]string{"RCPT": "550 no such user"}, want: "set recipient"},
		{name: "data", replies: map[string]string{"DATA": "554 rejected"}, want: "start message"},
		{name: "end of data", replies: map[string]string{"END": "552 too large"}, want: "finish message"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, settings := startFakeSMTP(t, tt.replies)
			settings.User, settings.Password = tt.user, "secret"

			err := NewNotificationService().WithSMTP(settings).Send(context.Background(), testEmail())
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Send error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestSendSMTPInvalidInput(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	_, closedPort, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split address: %v", err)
	}
	_ = listener.Close() // nobody listens on this port any more

	const from = "no-reply@flowmarket.local"
	tests := []struct {
		name string
		from string
		to   string
		want string
	}{
		{name: "sender", from: "broken", to: "anna@example.com", want: "parse sender"},
		{name: "recipient", from: from, to: "broken", want: "parse recipient"},
		{name: "server is down", from: from, to: "anna@example.com", want: "connect"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := SMTPSettings{Host: "127.0.0.1", Port: closedPort, From: tt.from}

			err := NewNotificationService().WithSMTP(settings).Send(context.Background(), &models.EmailNotification{To: tt.to})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Send error = %v, want %q", err, tt.want)
			}
		})
	}
}
