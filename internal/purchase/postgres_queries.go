package purchase

import (
	"context"
	"errors"
	"fmt"

	"github.com/christolx/cartlabs/internal/domain"
	"github.com/jackc/pgx/v5"
)

func (r *PostgresRepository) ListPurchases(ctx context.Context, buyerID string) ([]Purchase, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text FROM purchases WHERE buyer_id=$1 ORDER BY created_at DESC`, buyerID)
	if err != nil {
		return nil, fmt.Errorf("list purchase IDs: %w", err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan purchase ID: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate purchase IDs: %w", err)
	}
	result := make([]Purchase, 0, len(ids))
	for _, id := range ids {
		item, err := loadPurchase(ctx, r.pool, id)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func (r *PostgresRepository) FindPurchase(ctx context.Context, buyerID, purchaseID string) (Purchase, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM purchases WHERE id=$1 AND buyer_id=$2)`, purchaseID, buyerID).Scan(&exists); err != nil {
		return Purchase{}, fmt.Errorf("authorize purchase: %w", err)
	}
	if !exists {
		return Purchase{}, domain.ErrNotFound
	}
	return loadPurchase(ctx, r.pool, purchaseID)
}

func findPurchaseByKey(ctx context.Context, db queryer, buyerID, key string) (Purchase, error) {
	var id string
	err := db.QueryRow(ctx, `SELECT id::text FROM purchases WHERE buyer_id=$1 AND idempotency_key=$2`, buyerID, key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Purchase{}, domain.ErrNotFound
	}
	if err != nil {
		return Purchase{}, fmt.Errorf("find idempotent purchase: %w", err)
	}
	return loadPurchase(ctx, db, id)
}

func loadPurchase(ctx context.Context, db queryer, purchaseID string) (Purchase, error) {
	var result Purchase
	var intentID *string
	err := db.QueryRow(ctx, `
		SELECT id::text,reference,buyer_id::text,status::text,payment_status::text,payment_intent_id,currency,
			subtotal_minor,total_minor,reservation_expires_at,created_at,updated_at
		FROM purchases WHERE id=$1`, purchaseID).Scan(&result.ID, &result.Reference, &result.BuyerID, &result.Status,
		&result.PaymentStatus, &intentID, &result.Currency, &result.SubtotalMinor, &result.TotalMinor,
		&result.ReservationExpiresAt, &result.CreatedAt, &result.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Purchase{}, domain.ErrNotFound
	}
	if err != nil {
		return Purchase{}, fmt.Errorf("scan purchase: %w", err)
	}
	if intentID != nil {
		result.PaymentIntentID = *intentID
	}
	orders, err := loadSellerOrders(ctx, db, purchaseID, "")
	if err != nil {
		return Purchase{}, err
	}
	result.SellerOrders = orders
	return result, nil
}

func loadSellerOrders(ctx context.Context, db queryer, purchaseID, sellerID string) ([]SellerOrder, error) {
	query := `
		SELECT so.id::text,so.purchase_id::text,p.reference,so.store_id::text,s.name,so.status::text,so.currency,
			so.subtotal_minor,so.processing_at,so.shipped_at,so.delivered_at,so.cancelled_at,so.cancellation_reason,
			so.created_at,so.updated_at
		FROM seller_orders so JOIN purchases p ON p.id=so.purchase_id JOIN stores s ON s.id=so.store_id`
	args := []any{}
	if purchaseID != "" {
		query += ` WHERE so.purchase_id=$1 ORDER BY s.name`
		args = append(args, purchaseID)
	} else {
		query += ` WHERE s.seller_id=$1 ORDER BY so.created_at DESC`
		args = append(args, sellerID)
	}
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list seller orders: %w", err)
	}
	defer rows.Close()
	orders := []SellerOrder{}
	for rows.Next() {
		var order SellerOrder
		if err := rows.Scan(&order.ID, &order.PurchaseID, &order.Reference, &order.StoreID, &order.StoreName,
			&order.Status, &order.Currency, &order.SubtotalMinor, &order.ProcessingAt, &order.ShippedAt,
			&order.DeliveredAt, &order.CancelledAt, &order.CancellationReason, &order.CreatedAt, &order.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan seller order: %w", err)
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate seller orders: %w", err)
	}
	for index := range orders {
		items, err := loadPurchaseItems(ctx, db, orders[index].ID)
		if err != nil {
			return nil, err
		}
		orders[index].Items = items
	}
	return orders, nil
}

func loadPurchaseItems(ctx context.Context, db queryer, orderID string) ([]PurchaseItem, error) {
	rows, err := db.Query(ctx, `
		SELECT id::text,product_id::text,variant_id::text,product_name,variant_name,sku,image_url,quantity,
			unit_price_minor,line_total_minor,currency,
			EXISTS (SELECT 1 FROM reviews WHERE reviews.purchase_item_id=purchase_items.id)
		FROM purchase_items WHERE seller_order_id=$1 ORDER BY product_name,variant_name`, orderID)
	if err != nil {
		return nil, fmt.Errorf("list purchase items: %w", err)
	}
	defer rows.Close()
	items := []PurchaseItem{}
	for rows.Next() {
		var item PurchaseItem
		if err := rows.Scan(&item.ID, &item.ProductID, &item.VariantID, &item.ProductName, &item.VariantName,
			&item.SKU, &item.ImageURL, &item.Quantity, &item.UnitPriceMinor, &item.LineTotalMinor, &item.Currency,
			&item.Reviewed); err != nil {
			return nil, fmt.Errorf("scan purchase item: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) ListSellerOrders(ctx context.Context, sellerID string) ([]SellerOrder, error) {
	return loadSellerOrders(ctx, r.pool, "", sellerID)
}

func (r *PostgresRepository) ListNotifications(ctx context.Context, userID string) ([]Notification, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text,kind,title,body,href,read_at,created_at FROM notifications
		WHERE user_id=$1 ORDER BY created_at DESC LIMIT 100`, userID)
	if err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()
	items := []Notification{}
	for rows.Next() {
		var item Notification
		if err := rows.Scan(&item.ID, &item.Kind, &item.Title, &item.Body, &item.Href, &item.ReadAt, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan notification: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
