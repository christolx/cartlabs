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

func (r *PostgresRepository) Cart(ctx context.Context, buyerID string) (Cart, error) {
	if _, err := r.ensureCart(ctx, r.pool, buyerID, time.Now().UTC()); err != nil {
		return Cart{}, err
	}
	return loadCart(ctx, r.pool, buyerID)
}

func (r *PostgresRepository) ensureCart(ctx context.Context, db queryer, buyerID string, now time.Time) (string, error) {
	id, err := database.NewID()
	if err != nil {
		return "", err
	}
	var cartID string
	err = db.QueryRow(ctx, `
		INSERT INTO carts (id,buyer_id,currency,created_at,updated_at)
		VALUES ($1,$2,'IDR',$3,$3)
		ON CONFLICT (buyer_id) DO UPDATE SET buyer_id=EXCLUDED.buyer_id
		RETURNING id::text`, id, buyerID, now).Scan(&cartID)
	if err != nil {
		return "", fmt.Errorf("ensure cart: %w", err)
	}
	return cartID, nil
}

func (r *PostgresRepository) SetCartItem(ctx context.Context, buyerID, variantID string, quantity int, now time.Time) (Cart, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Cart{}, fmt.Errorf("begin cart update: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var stock int
	var active bool
	var productStatus, storeStatus string
	err = tx.QueryRow(ctx, `
		SELECT pv.stock,pv.active,p.status::text,s.status::text
		FROM product_variants pv
		JOIN products p ON p.id=pv.product_id
		JOIN stores s ON s.id=p.store_id
		WHERE pv.id=$1
		FOR SHARE OF p,s`, variantID).Scan(&stock, &active, &productStatus, &storeStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return Cart{}, domain.ErrNotFound
	}
	if err != nil {
		return Cart{}, fmt.Errorf("inspect cart variant: %w", err)
	}
	if !active || productStatus != "published" || storeStatus != "approved" || quantity > stock {
		return Cart{}, domain.ErrConflict
	}
	cartID, err := r.ensureCart(ctx, tx, buyerID, now)
	if err != nil {
		return Cart{}, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO cart_items (cart_id,variant_id,quantity,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$4)
		ON CONFLICT (cart_id,variant_id) DO UPDATE SET quantity=EXCLUDED.quantity,updated_at=EXCLUDED.updated_at`,
		cartID, variantID, quantity, now)
	if err != nil {
		return Cart{}, fmt.Errorf("upsert cart item: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE carts SET updated_at=$2 WHERE id=$1`, cartID, now); err != nil {
		return Cart{}, fmt.Errorf("touch cart: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Cart{}, fmt.Errorf("commit cart update: %w", err)
	}
	return loadCart(ctx, r.pool, buyerID)
}

func (r *PostgresRepository) RemoveCartItem(ctx context.Context, buyerID, variantID string, now time.Time) (Cart, error) {
	tag, err := r.pool.Exec(ctx, `
		WITH target AS (SELECT id FROM carts WHERE buyer_id=$1)
		DELETE FROM cart_items ci USING target WHERE ci.cart_id=target.id AND ci.variant_id=$2`, buyerID, variantID)
	if err != nil {
		return Cart{}, fmt.Errorf("remove cart item: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Cart{}, domain.ErrNotFound
	}
	if _, err := r.pool.Exec(ctx, `UPDATE carts SET updated_at=$2 WHERE buyer_id=$1`, buyerID, now); err != nil {
		return Cart{}, fmt.Errorf("touch cart: %w", err)
	}
	return loadCart(ctx, r.pool, buyerID)
}

func loadCart(ctx context.Context, db queryer, buyerID string) (Cart, error) {
	var result Cart
	err := db.QueryRow(ctx, `SELECT id::text,currency,updated_at FROM carts WHERE buyer_id=$1`, buyerID).
		Scan(&result.ID, &result.Currency, &result.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Cart{}, domain.ErrNotFound
	}
	if err != nil {
		return Cart{}, fmt.Errorf("scan cart: %w", err)
	}
	rows, err := db.Query(ctx, `
		SELECT s.id::text,s.name,pv.id::text,p.id::text,p.name,p.slug,pv.name,pv.sku,
			COALESCE((SELECT pi.url FROM product_images pi WHERE pi.product_id=p.id ORDER BY pi.position LIMIT 1),''),
			ci.quantity,pv.stock,pv.price_minor,(pv.price_minor*ci.quantity),pv.currency
		FROM cart_items ci
		JOIN product_variants pv ON pv.id=ci.variant_id
		JOIN products p ON p.id=pv.product_id
		JOIN stores s ON s.id=p.store_id
		WHERE ci.cart_id=$1
		ORDER BY s.name,p.name,pv.name`, result.ID)
	if err != nil {
		return Cart{}, fmt.Errorf("list cart items: %w", err)
	}
	defer rows.Close()
	result.Stores = []CartStore{}
	storeIndexes := map[string]int{}
	for rows.Next() {
		var storeID, storeName string
		var item CartItem
		if err := rows.Scan(&storeID, &storeName, &item.VariantID, &item.ProductID, &item.ProductName, &item.ProductSlug,
			&item.VariantName, &item.SKU, &item.ImageURL, &item.Quantity, &item.AvailableStock,
			&item.UnitPriceMinor, &item.LineTotalMinor, &item.Currency); err != nil {
			return Cart{}, fmt.Errorf("scan cart item: %w", err)
		}
		index, exists := storeIndexes[storeID]
		if !exists {
			index = len(result.Stores)
			storeIndexes[storeID] = index
			result.Stores = append(result.Stores, CartStore{StoreID: storeID, StoreName: storeName, Items: []CartItem{}})
		}
		result.Stores[index].Items = append(result.Stores[index].Items, item)
		result.Stores[index].SubtotalMinor += item.LineTotalMinor
		result.SubtotalMinor += item.LineTotalMinor
		result.TotalQuantity += item.Quantity
	}
	if err := rows.Err(); err != nil {
		return Cart{}, fmt.Errorf("iterate cart items: %w", err)
	}
	return result, nil
}
