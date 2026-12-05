package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/christolx/cartlabs/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
)

type Outbox struct{ pool *pgxpool.Pool }

func NewOutbox(pool *pgxpool.Pool) *Outbox { return &Outbox{pool: pool} }

func (o *Outbox) RelayOne(ctx context.Context, publisher Publisher, now time.Time) (bool, error) {
	ctx, span := otel.Tracer(tracerName).Start(ctx, "outbox.relay")
	defer span.End()
	tx, err := o.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin outbox relay: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var event Event
	var payload []byte
	var attempts int
	err = tx.QueryRow(ctx, `
		SELECT id::text,event_type,occurred_at,payload,attempts FROM outbox_events
		WHERE published_at IS NULL AND dead_lettered_at IS NULL AND next_attempt_at <= $1
		ORDER BY next_attempt_at,occurred_at,id FOR UPDATE SKIP LOCKED LIMIT 1`, now).
		Scan(&event.ID, &event.Type, &event.OccurredAt, &payload, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim outbox event: %w", err)
	}
	event.Data = json.RawMessage(payload)
	body, err := json.Marshal(event)
	if err != nil {
		return true, fmt.Errorf("encode outbox event: %w", err)
	}
	if err := publisher.Publish(ctx, event.Type, body); err != nil {
		message := err.Error()
		if len(message) > 1000 {
			message = message[:1000]
		}
		attempts++
		delay := time.Second * time.Duration(1<<min(attempts, 6))
		if _, updateErr := tx.Exec(ctx, `UPDATE outbox_events SET attempts=$2::integer,last_error=$3,next_attempt_at=$4,
			dead_lettered_at=CASE WHEN $2::integer >= $5::integer THEN $6::timestamptz ELSE dead_lettered_at END WHERE id=$1`,
			event.ID, attempts, message, now.Add(delay), maxAttempts, now); updateErr != nil {
			return true, fmt.Errorf("record outbox failure: %w", updateErr)
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return true, fmt.Errorf("commit outbox failure: %w", commitErr)
		}
		return true, fmt.Errorf("publish outbox event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE outbox_events SET published_at=$2,attempts=attempts+1,last_error='' WHERE id=$1`, event.ID, now); err != nil {
		return true, fmt.Errorf("mark outbox event published: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return true, fmt.Errorf("commit outbox relay: %w", err)
	}
	return true, nil
}

func (o *Outbox) ReplayDeadLetters(ctx context.Context, limit int, now time.Time) (int64, error) {
	if limit < 1 || limit > 1000 {
		return 0, domain.ErrInvalid
	}
	result, err := o.pool.Exec(ctx, `WITH selected AS (
		SELECT id FROM outbox_events WHERE dead_lettered_at IS NOT NULL ORDER BY dead_lettered_at,id LIMIT $1 FOR UPDATE SKIP LOCKED
	) UPDATE outbox_events o SET attempts=0,last_error='',next_attempt_at=$2,dead_lettered_at=NULL
	FROM selected WHERE o.id=selected.id`, limit, now)
	if err != nil {
		return 0, fmt.Errorf("replay outbox dead letters: %w", err)
	}
	return result.RowsAffected(), nil
}
