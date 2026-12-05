package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// Execer is satisfied by pgx.Tx, *pgx.Conn and *pgxpool.Pool.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// NewID returns a time-ordered UUIDv7, the primary key format used by every
// table.
func NewID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("generate UUID: %w", err)
	}
	return id.String(), nil
}

// AuditEntry is one row of audit_log. Metadata is stored as JSON.
type AuditEntry struct {
	ActorID      string
	Action       string
	ResourceType string
	ResourceID   string
	Metadata     any
	At           time.Time
}

// InsertAudit appends entry to audit_log.
func InsertAudit(ctx context.Context, db Execer, entry AuditEntry) error {
	id, err := NewID()
	if err != nil {
		return err
	}
	metadata, err := json.Marshal(entry.Metadata)
	if err != nil {
		return fmt.Errorf("encode audit metadata: %w", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO audit_log (id,actor_id,action,resource_type,resource_id,metadata,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, id, entry.ActorID, entry.Action, entry.ResourceType, entry.ResourceID, metadata, entry.At); err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}

// LedgerEntry is one row of inventory_ledger: a stock change and the stock
// level it produced.
type LedgerEntry struct {
	VariantID      string
	ActorID        string
	Delta          int
	ResultingStock int
	Reason         string
	At             time.Time
}

// InsertInventoryLedger appends entry to inventory_ledger.
func InsertInventoryLedger(ctx context.Context, db Execer, entry LedgerEntry) error {
	id, err := NewID()
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO inventory_ledger (id,variant_id,actor_id,delta,resulting_stock,reason,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, id, entry.VariantID, entry.ActorID, entry.Delta, entry.ResultingStock, entry.Reason, entry.At)
	return err
}

// IsUniqueViolation reports whether err is a PostgreSQL unique_violation,
// optionally restricted to the named constraints.
func IsUniqueViolation(err error, constraints ...string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	return len(constraints) == 0 || slices.Contains(constraints, pgErr.ConstraintName)
}
