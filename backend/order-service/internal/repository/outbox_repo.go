package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Execer is implemented by both *pgxpool.Pool and pgx.Tx.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// AddOutboxEvent stores an event to publish. Call it with the transaction that changes the order,
// so the event is saved if and only if the change is committed.
func AddOutboxEvent(ctx context.Context, db Execer, queue string, event any) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode outbox event: %w", err)
	}
	_, err = db.Exec(ctx, `INSERT INTO outbox_events (queue, payload) VALUES ($1, $2::jsonb)`, queue, string(payload))
	if err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

// OutboxRepository reads pending events for the relay.
type OutboxRepository struct {
	db *pgxpool.Pool
}

// NewOutboxRepository creates an OutboxRepository.
func NewOutboxRepository(db *pgxpool.Pool) *OutboxRepository {
	return &OutboxRepository{db: db}
}

// Publish saves the event in the outbox; the relay sends it to the queue later,
// so it is not lost while RabbitMQ is unavailable.
func (r *OutboxRepository) Publish(ctx context.Context, queue string, event any) error {
	return AddOutboxEvent(ctx, r.db, queue, event)
}

// Dispatch publishes up to limit pending events in order and marks them as sent. Rows are locked
// with SKIP LOCKED, so several replicas never send the same batch. It stops at the first
// failure and returns the number of events sent before it.
func (r *OutboxRepository) Dispatch(ctx context.Context, limit int, publish func(ctx context.Context, queue string, body []byte) error) (int, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin outbox transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		`SELECT id, queue, payload::text FROM outbox_events
		 WHERE sent_at IS NULL ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, fmt.Errorf("select outbox events: %w", err)
	}
	type pending struct {
		id      int64
		queue   string
		payload string
	}
	var batch []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.queue, &p.payload); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan outbox event: %w", err)
		}
		batch = append(batch, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("read outbox events: %w", err)
	}

	sent := 0
	var publishErr error
	for _, p := range batch {
		if err := publish(ctx, p.queue, []byte(p.payload)); err != nil {
			publishErr = err
			_, _ = tx.Exec(ctx, `UPDATE outbox_events SET attempts = attempts + 1, last_error = $2 WHERE id = $1`, p.id, err.Error())
			break
		}
		if _, err := tx.Exec(ctx, `UPDATE outbox_events SET sent_at = now() WHERE id = $1`, p.id); err != nil {
			return sent, fmt.Errorf("mark outbox event sent: %w", err)
		}
		sent++
	}
	if err := tx.Commit(ctx); err != nil {
		return sent, fmt.Errorf("commit outbox batch: %w", err)
	}
	return sent, publishErr
}

// PurgeSent deletes events that were sent more than olderThan ago.
func (r *OutboxRepository) PurgeSent(ctx context.Context, olderThan time.Duration) (int64, error) {
	tag, err := r.db.Exec(ctx,
		`DELETE FROM outbox_events WHERE sent_at IS NOT NULL AND sent_at < now() - make_interval(secs => $1)`,
		olderThan.Seconds())
	if err != nil {
		return 0, fmt.Errorf("purge outbox events: %w", err)
	}
	return tag.RowsAffected(), nil
}

// OutboxMessage is an event saved together with a database change and published later.
type OutboxMessage struct {
	Queue string
	Event any
}

func addOutboxMessages(ctx context.Context, db Execer, messages []OutboxMessage) error {
	for _, m := range messages {
		if err := AddOutboxEvent(ctx, db, m.Queue, m.Event); err != nil {
			return err
		}
	}
	return nil
}
