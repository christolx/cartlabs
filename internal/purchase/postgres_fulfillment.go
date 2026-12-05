package purchase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/christolx/cartlabs/internal/database"

	"github.com/christolx/cartlabs/internal/domain"
	"github.com/jackc/pgx/v5"
)

func (r *PostgresRepository) UpdateSellerOrder(ctx context.Context, sellerID, orderID, target, reason string, now time.Time) (SellerOrder, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return SellerOrder{}, fmt.Errorf("begin fulfillment update: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var purchaseID, buyerID, reference, current, ownerID string
	err = tx.QueryRow(ctx, `
		SELECT so.purchase_id::text,p.buyer_id::text,p.reference,so.status::text,s.seller_id::text
		FROM seller_orders so JOIN purchases p ON p.id=so.purchase_id JOIN stores s ON s.id=so.store_id
		WHERE so.id=$1 FOR UPDATE OF so`, orderID).Scan(&purchaseID, &buyerID, &reference, &current, &ownerID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && ownerID != sellerID {
		return SellerOrder{}, domain.ErrNotFound
	}
	if err != nil {
		return SellerOrder{}, fmt.Errorf("lock seller order: %w", err)
	}
	allowed := map[string]map[string]bool{
		StatusPaid:       {StatusProcessing: true, StatusCancelled: true},
		StatusProcessing: {StatusShipped: true, StatusCancelled: true},
		StatusShipped:    {StatusDelivered: true},
	}
	if !allowed[current][target] {
		return SellerOrder{}, domain.ErrConflict
	}
	if target == StatusCancelled {
		if err := releaseOrderInventory(ctx, tx, orderID, purchaseID, sellerID, reason, now); err != nil {
			return SellerOrder{}, err
		}
	}
	_, err = tx.Exec(ctx, `
		UPDATE seller_orders SET status=$2::seller_order_status,updated_at=$3,
			processing_at=CASE WHEN $2::text='processing' THEN $3 ELSE processing_at END,
			shipped_at=CASE WHEN $2::text='shipped' THEN $3 ELSE shipped_at END,
			delivered_at=CASE WHEN $2::text='delivered' THEN $3 ELSE delivered_at END,
			cancelled_at=CASE WHEN $2::text='cancelled' THEN $3 ELSE cancelled_at END,
			cancellation_reason=CASE WHEN $2::text='cancelled' THEN $4 ELSE cancellation_reason END
		WHERE id=$1`, orderID, target, now, reason)
	if err != nil {
		return SellerOrder{}, fmt.Errorf("update seller order: %w", err)
	}
	if target == StatusCancelled {
		var remaining int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM seller_orders WHERE purchase_id=$1 AND status <> 'cancelled'`, purchaseID).Scan(&remaining); err != nil {
			return SellerOrder{}, fmt.Errorf("count active seller orders: %w", err)
		}
		if remaining == 0 {
			if _, err := tx.Exec(ctx, `UPDATE purchases SET status='cancelled',updated_at=$2 WHERE id=$1`, purchaseID, now); err != nil {
				return SellerOrder{}, fmt.Errorf("cancel parent purchase: %w", err)
			}
		}
	}
	if err := insertAudit(ctx, tx, sellerID, "seller_order."+target, "seller_order", orderID,
		map[string]any{"from": current, "to": target, "reason": reason}, now); err != nil {
		return SellerOrder{}, err
	}
	if err := insertOutbox(ctx, tx, purchaseID, "order."+target, map[string]any{
		"purchaseId": purchaseID, "orderId": orderID, "reference": reference, "status": target,
		"recipientIds": []string{buyerID, sellerID},
	}, now); err != nil {
		return SellerOrder{}, err
	}
	orders, err := loadSellerOrders(ctx, tx, purchaseID, "")
	if err != nil {
		return SellerOrder{}, err
	}
	var result SellerOrder
	for _, order := range orders {
		if order.ID == orderID {
			result = order
			break
		}
	}
	if result.ID == "" {
		return SellerOrder{}, domain.ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return SellerOrder{}, fmt.Errorf("commit fulfillment update: %w", err)
	}
	return result, nil
}

func (r *PostgresRepository) CancelPurchase(ctx context.Context, buyerID, purchaseID, reason string, now time.Time) (Purchase, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Purchase{}, fmt.Errorf("begin purchase cancellation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var reference, status, paymentStatus string
	err = tx.QueryRow(ctx, `SELECT reference,status::text,payment_status::text FROM purchases WHERE id=$1 AND buyer_id=$2 FOR UPDATE`,
		purchaseID, buyerID).Scan(&reference, &status, &paymentStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return Purchase{}, domain.ErrNotFound
	}
	if err != nil {
		return Purchase{}, fmt.Errorf("lock purchase cancellation: %w", err)
	}
	if status != StatusPendingPayment && status != StatusPaid {
		return Purchase{}, domain.ErrConflict
	}
	rows, err := tx.Query(ctx, `SELECT id::text,status::text FROM seller_orders WHERE purchase_id=$1 ORDER BY id FOR UPDATE`, purchaseID)
	if err != nil {
		return Purchase{}, fmt.Errorf("lock cancellation orders: %w", err)
	}
	type orderState struct{ id, status string }
	orders := []orderState{}
	for rows.Next() {
		var order orderState
		if err := rows.Scan(&order.id, &order.status); err != nil {
			rows.Close()
			return Purchase{}, fmt.Errorf("scan cancellation order: %w", err)
		}
		if order.status != StatusPendingPayment && order.status != StatusPaid {
			rows.Close()
			return Purchase{}, domain.ErrConflict
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Purchase{}, fmt.Errorf("iterate cancellation orders: %w", err)
	}
	rows.Close()
	for _, order := range orders {
		if err := releaseOrderInventory(ctx, tx, order.id, purchaseID, buyerID, reason, now); err != nil {
			return Purchase{}, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE seller_orders SET status='cancelled',cancelled_at=$2,cancellation_reason=$3,updated_at=$2 WHERE purchase_id=$1`,
		purchaseID, now, reason); err != nil {
		return Purchase{}, fmt.Errorf("cancel purchase seller orders: %w", err)
	}
	if status == StatusPendingPayment {
		paymentStatus = "cancelled"
	}
	if _, err := tx.Exec(ctx, `UPDATE purchases SET status='cancelled',payment_status=$2,updated_at=$3 WHERE id=$1`, purchaseID, paymentStatus, now); err != nil {
		return Purchase{}, fmt.Errorf("cancel purchase: %w", err)
	}
	recipients, err := purchaseRecipients(ctx, tx, purchaseID)
	if err != nil {
		return Purchase{}, err
	}
	if err := insertAudit(ctx, tx, buyerID, "purchase.cancelled", "purchase", purchaseID,
		map[string]any{"from": status, "reason": reason}, now); err != nil {
		return Purchase{}, err
	}
	if err := insertOutbox(ctx, tx, purchaseID, "purchase.cancelled", map[string]any{
		"purchaseId": purchaseID, "reference": reference, "status": StatusCancelled, "recipientIds": recipients,
	}, now); err != nil {
		return Purchase{}, err
	}
	result, err := loadPurchase(ctx, tx, purchaseID)
	if err != nil {
		return Purchase{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Purchase{}, fmt.Errorf("commit purchase cancellation: %w", err)
	}
	return result, nil
}

func releaseOrderInventory(ctx context.Context, tx pgx.Tx, orderID, purchaseID, actorID, reason string, now time.Time) error {
	rows, err := tx.Query(ctx, `
		SELECT pi.variant_id::text,pi.quantity,ir.id::text
		FROM purchase_items pi JOIN inventory_reservations ir ON ir.purchase_id=$2 AND ir.variant_id=pi.variant_id
		WHERE pi.seller_order_id=$1 AND ir.status IN ('active','converted') ORDER BY pi.variant_id FOR UPDATE OF ir`, orderID, purchaseID)
	if err != nil {
		return fmt.Errorf("lock order inventory: %w", err)
	}
	type item struct {
		variantID     string
		quantity      int
		reservationID string
	}
	items := []item{}
	for rows.Next() {
		var current item
		if err := rows.Scan(&current.variantID, &current.quantity, &current.reservationID); err != nil {
			rows.Close()
			return fmt.Errorf("scan order inventory: %w", err)
		}
		items = append(items, current)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate order inventory: %w", err)
	}
	rows.Close()
	if len(items) == 0 {
		return domain.ErrConflict
	}
	for _, current := range items {
		var stock int
		if err := tx.QueryRow(ctx, `UPDATE product_variants SET stock=stock+$2,updated_at=$3 WHERE id=$1 RETURNING stock`,
			current.variantID, current.quantity, now).Scan(&stock); err != nil {
			return fmt.Errorf("restore cancelled inventory: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE inventory_reservations SET status='released',resolved_at=$2 WHERE id=$1`, current.reservationID, now); err != nil {
			return fmt.Errorf("release cancelled reservation: %w", err)
		}
		if err := database.InsertInventoryLedger(ctx, tx, database.LedgerEntry{VariantID: current.variantID, ActorID: actorID,
			Delta: current.quantity, ResultingStock: stock, Reason: "order cancelled: " + reason, At: now}); err != nil {
			return fmt.Errorf("record cancelled inventory: %w", err)
		}
	}
	return nil
}
