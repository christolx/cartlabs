package purchase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

type queryer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func newID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("generate UUID: %w", err)
	}
	return id.String(), nil
}

func purchaseReference(id string) string {
	return "CL-" + strings.ToUpper(strings.ReplaceAll(id, "-", "")[:12])
}

func insertOutbox(ctx context.Context, tx pgx.Tx, aggregateID, eventType string, payload any, now time.Time) error {
	id, err := newID()
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode outbox event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO outbox_events (id,aggregate_type,aggregate_id,event_type,payload,occurred_at)
		VALUES ($1,'purchase',$2,$3,$4,$5)`, id, aggregateID, eventType, encoded, now); err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

func purchaseRecipients(ctx context.Context, tx pgx.Tx, purchaseID string) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT buyer_id::text FROM purchases WHERE id=$1
		UNION
		SELECT s.seller_id::text FROM seller_orders so JOIN stores s ON s.id=so.store_id WHERE so.purchase_id=$1`, purchaseID)
	if err != nil {
		return nil, fmt.Errorf("list purchase recipients: %w", err)
	}
	defer rows.Close()
	recipients := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan purchase recipient: %w", err)
		}
		recipients = append(recipients, id)
	}
	return recipients, rows.Err()
}

func insertAudit(ctx context.Context, tx pgx.Tx, actorID, action, resourceType, resourceID string, data any, now time.Time) error {
	id, err := newID()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode audit event: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_log (id,actor_id,action,resource_type,resource_id,metadata,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, id, actorID, action, resourceType, resourceID, raw, now); err != nil {
		return fmt.Errorf("insert audit event: %w", err)
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	return errors.As(err, &pgErr) && pgErr.SQLState() == "23505"
}
