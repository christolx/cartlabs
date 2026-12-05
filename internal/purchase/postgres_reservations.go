package purchase

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func releaseReservationRows(ctx context.Context, tx pgx.Tx, purchaseID, actorID, resolution, reason string, now time.Time) error {
	rows, err := tx.Query(ctx, `
		SELECT variant_id::text,quantity FROM inventory_reservations
		WHERE purchase_id=$1 AND status='active' ORDER BY variant_id FOR UPDATE`, purchaseID)
	if err != nil {
		return fmt.Errorf("lock reservations: %w", err)
	}
	type reserved struct {
		variantID string
		quantity  int
	}
	reservations := []reserved{}
	for rows.Next() {
		var item reserved
		if err := rows.Scan(&item.variantID, &item.quantity); err != nil {
			rows.Close()
			return fmt.Errorf("scan reservation: %w", err)
		}
		reservations = append(reservations, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate reservations: %w", err)
	}
	rows.Close()
	for _, item := range reservations {
		var resultingStock int
		if err := tx.QueryRow(ctx, `UPDATE product_variants SET stock=stock+$2,updated_at=$3 WHERE id=$1 RETURNING stock`,
			item.variantID, item.quantity, now).Scan(&resultingStock); err != nil {
			return fmt.Errorf("release inventory: %w", err)
		}
		ledgerID, err := newID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_ledger (id,variant_id,actor_id,delta,resulting_stock,reason,created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`, ledgerID, item.variantID, actorID, item.quantity, resultingStock, reason, now); err != nil {
			return fmt.Errorf("record inventory release: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE inventory_reservations SET status=$2,resolved_at=$3 WHERE purchase_id=$1 AND status='active'`,
		purchaseID, resolution, now); err != nil {
		return fmt.Errorf("resolve reservations: %w", err)
	}
	return nil
}

func (r *PostgresRepository) ExpireReservations(ctx context.Context, now time.Time) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin reservation expiry: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `
		SELECT id::text,buyer_id::text,reference FROM purchases
		WHERE status='pending_payment' AND reservation_expires_at <= $1
		ORDER BY reservation_expires_at,id FOR UPDATE SKIP LOCKED LIMIT 50`, now)
	if err != nil {
		return 0, fmt.Errorf("list expired purchases: %w", err)
	}
	type expired struct{ id, buyerID, reference string }
	items := []expired{}
	for rows.Next() {
		var item expired
		if err := rows.Scan(&item.id, &item.buyerID, &item.reference); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan expired purchase: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("iterate expired purchases: %w", err)
	}
	rows.Close()
	for _, item := range items {
		if err := releaseReservationRows(ctx, tx, item.id, item.buyerID, "expired", "reservation expired", now); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `UPDATE purchases SET status='expired',payment_status='expired',updated_at=$2 WHERE id=$1`, item.id, now); err != nil {
			return 0, fmt.Errorf("expire purchase: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE seller_orders SET status='cancelled',updated_at=$2 WHERE purchase_id=$1`, item.id, now); err != nil {
			return 0, fmt.Errorf("cancel expired seller orders: %w", err)
		}
		if err := insertOutbox(ctx, tx, item.id, "purchase.expired", map[string]any{
			"purchaseId": item.id, "reference": item.reference, "status": "expired", "recipientIds": []string{item.buyerID},
		}, now); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit reservation expiry: %w", err)
	}
	return len(items), nil
}
