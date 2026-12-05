package purchase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/christolx/cartlabs/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type checkoutItem struct {
	CartItem
	StoreID   string
	StoreName string
}

func (r *PostgresRepository) Checkout(ctx context.Context, buyerID, idempotencyKey string, now, expiresAt time.Time) (Purchase, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Purchase{}, false, fmt.Errorf("begin checkout: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if existing, findErr := findPurchaseByKey(ctx, tx, buyerID, idempotencyKey); findErr == nil {
		return existing, false, nil
	} else if !errors.Is(findErr, domain.ErrNotFound) {
		return Purchase{}, false, findErr
	}

	var cartID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM carts WHERE buyer_id=$1 FOR UPDATE`, buyerID).Scan(&cartID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Purchase{}, false, domain.ErrConflict
	}
	if err != nil {
		return Purchase{}, false, fmt.Errorf("lock cart: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT pv.id::text,p.id::text,p.name,p.slug,pv.name,pv.sku,
			COALESCE((SELECT pi.url FROM product_images pi WHERE pi.product_id=p.id ORDER BY pi.position LIMIT 1),''),
			ci.quantity,pv.stock,pv.price_minor,(pv.price_minor*ci.quantity),pv.currency,
			s.id::text,s.name,pv.active,p.status::text,s.status::text
		FROM cart_items ci
		JOIN product_variants pv ON pv.id=ci.variant_id
		JOIN products p ON p.id=pv.product_id
		JOIN stores s ON s.id=p.store_id
		WHERE ci.cart_id=$1
		ORDER BY pv.id
		FOR UPDATE OF pv
		FOR SHARE OF p,s`, cartID)
	if err != nil {
		return Purchase{}, false, fmt.Errorf("lock checkout items: %w", err)
	}
	items := []checkoutItem{}
	for rows.Next() {
		var item checkoutItem
		var active bool
		var productStatus, storeStatus string
		if err := rows.Scan(&item.VariantID, &item.ProductID, &item.ProductName, &item.ProductSlug, &item.VariantName,
			&item.SKU, &item.ImageURL, &item.Quantity, &item.AvailableStock, &item.UnitPriceMinor,
			&item.LineTotalMinor, &item.Currency, &item.StoreID, &item.StoreName, &active,
			&productStatus, &storeStatus); err != nil {
			rows.Close()
			return Purchase{}, false, fmt.Errorf("scan checkout item: %w", err)
		}
		if !active || productStatus != "published" || storeStatus != "approved" ||
			item.Currency != "IDR" || item.Quantity > item.AvailableStock {
			rows.Close()
			return Purchase{}, false, domain.ErrConflict
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Purchase{}, false, fmt.Errorf("iterate checkout items: %w", err)
	}
	rows.Close()
	if len(items) == 0 {
		return Purchase{}, false, domain.ErrConflict
	}

	purchaseID, err := newID()
	if err != nil {
		return Purchase{}, false, err
	}
	reference := purchaseReference(purchaseID)
	var total int64
	for _, item := range items {
		total += item.LineTotalMinor
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO purchases (id,reference,buyer_id,idempotency_key,status,payment_status,currency,subtotal_minor,total_minor,reservation_expires_at,created_at,updated_at)
		VALUES ($1,$2,$3,$4,'pending_payment','pending','IDR',$5,$5,$6,$7,$7)`,
		purchaseID, reference, buyerID, idempotencyKey, total, expiresAt, now)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "purchases_buyer_idempotency_unique" {
			_ = tx.Rollback(ctx)
			existing, findErr := findPurchaseByKey(ctx, r.pool, buyerID, idempotencyKey)
			return existing, false, findErr
		}
		return Purchase{}, false, fmt.Errorf("create purchase: %w", err)
	}

	orderIDs := map[string]string{}
	orderSubtotals := map[string]int64{}
	for _, item := range items {
		orderSubtotals[item.StoreID] += item.LineTotalMinor
	}
	for storeID, subtotal := range orderSubtotals {
		orderID, idErr := newID()
		if idErr != nil {
			return Purchase{}, false, idErr
		}
		orderIDs[storeID] = orderID
		if _, err := tx.Exec(ctx, `
			INSERT INTO seller_orders (id,purchase_id,store_id,status,currency,subtotal_minor,created_at,updated_at)
			VALUES ($1,$2,$3,'pending_payment','IDR',$4,$5,$5)`, orderID, purchaseID, storeID, subtotal, now); err != nil {
			return Purchase{}, false, fmt.Errorf("create seller order: %w", err)
		}
	}

	for _, item := range items {
		var resultingStock int
		err := tx.QueryRow(ctx, `
			UPDATE product_variants SET stock=stock-$2,updated_at=$3
			WHERE id=$1 AND stock >= $2 RETURNING stock`, item.VariantID, item.Quantity, now).Scan(&resultingStock)
		if errors.Is(err, pgx.ErrNoRows) {
			return Purchase{}, false, domain.ErrConflict
		}
		if err != nil {
			return Purchase{}, false, fmt.Errorf("reserve inventory: %w", err)
		}
		itemID, idErr := newID()
		if idErr != nil {
			return Purchase{}, false, idErr
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_items (id,seller_order_id,product_id,variant_id,product_name,variant_name,sku,image_url,quantity,unit_price_minor,line_total_minor,currency,created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'IDR',$12)`, itemID, orderIDs[item.StoreID], item.ProductID,
			item.VariantID, item.ProductName, item.VariantName, item.SKU, item.ImageURL, item.Quantity,
			item.UnitPriceMinor, item.LineTotalMinor, now); err != nil {
			return Purchase{}, false, fmt.Errorf("snapshot purchase item: %w", err)
		}
		reservationID, idErr := newID()
		if idErr != nil {
			return Purchase{}, false, idErr
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_reservations (id,purchase_id,variant_id,quantity,status,expires_at,created_at)
			VALUES ($1,$2,$3,$4,'active',$5,$6)`, reservationID, purchaseID, item.VariantID, item.Quantity, expiresAt, now); err != nil {
			return Purchase{}, false, fmt.Errorf("record reservation: %w", err)
		}
		ledgerID, idErr := newID()
		if idErr != nil {
			return Purchase{}, false, idErr
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_ledger (id,variant_id,actor_id,delta,resulting_stock,reason,created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`, ledgerID, item.VariantID, buyerID, -item.Quantity, resultingStock,
			"reserved for "+reference, now); err != nil {
			return Purchase{}, false, fmt.Errorf("record reservation ledger: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM cart_items WHERE cart_id=$1`, cartID); err != nil {
		return Purchase{}, false, fmt.Errorf("clear checked out cart: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE carts SET updated_at=$2 WHERE id=$1`, cartID, now); err != nil {
		return Purchase{}, false, fmt.Errorf("touch checked out cart: %w", err)
	}
	if err := insertOutbox(ctx, tx, purchaseID, "purchase.created", map[string]any{
		"purchaseId": purchaseID, "reference": reference, "status": "pending_payment", "recipientIds": []string{buyerID},
	}, now); err != nil {
		return Purchase{}, false, err
	}
	result, err := loadPurchase(ctx, tx, purchaseID)
	if err != nil {
		return Purchase{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Purchase{}, false, fmt.Errorf("commit checkout: %w", err)
	}
	return result, true, nil
}
