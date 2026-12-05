package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/christolx/cartlabs/internal/database"
	"github.com/christolx/cartlabs/internal/domain"
	"github.com/jackc/pgx/v5"
)

func (r *PostgresRepository) ListForSeller(ctx context.Context, sellerID string) ([]Product, error) {
	return r.listProducts(ctx, `SELECT `+productSelect+` FROM products p JOIN stores s ON s.id=p.store_id JOIN categories c ON c.id=p.category_id WHERE s.seller_id=$1 ORDER BY p.updated_at DESC`, sellerID)
}

func (r *PostgresRepository) FindForSeller(ctx context.Context, sellerID, productID string) (Product, error) {
	value, err := scanProduct(r.pool.QueryRow(ctx, `SELECT `+productSelect+` FROM products p JOIN stores s ON s.id=p.store_id JOIN categories c ON c.id=p.category_id WHERE s.seller_id=$1 AND p.id=$2`, sellerID, productID))
	if err != nil {
		return Product{}, err
	}
	return r.loadDetails(ctx, value)
}

func (r *PostgresRepository) Create(ctx context.Context, sellerID string, value Product, actorID string) (Product, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Product{}, fmt.Errorf("begin create product: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	created, err := scanProduct(tx.QueryRow(ctx, `
		WITH inserted AS (
			INSERT INTO products (id,store_id,category_id,name,slug,description,status,created_at,updated_at)
			SELECT $1,s.id,$3,$4,$5,$6,'draft',$7,$7 FROM stores s WHERE s.seller_id=$2 AND s.status='approved'
			RETURNING *
		)
		SELECT `+productSelect+` FROM inserted p JOIN stores s ON s.id=p.store_id JOIN categories c ON c.id=p.category_id`,
		value.ID, sellerID, value.Category.ID, value.Name, value.Slug, value.Description, value.CreatedAt))
	if errors.Is(err, domain.ErrNotFound) {
		return Product{}, domain.ErrForbidden
	}
	if err != nil {
		return Product{}, mapWriteError(err)
	}
	if err := insertAudit(ctx, tx, actorID, "product.created", "product", created.ID, created.CreatedAt); err != nil {
		return Product{}, err
	}
	if err := insertSearchOutbox(ctx, tx, created); err != nil {
		return Product{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, fmt.Errorf("commit create product: %w", err)
	}
	return created, nil
}

func (r *PostgresRepository) Update(ctx context.Context, value Product, sellerID, actorID string) (Product, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Product{}, fmt.Errorf("begin update product: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	updated, err := scanProduct(tx.QueryRow(ctx, `
		WITH changed AS (
			UPDATE products p SET category_id=$3,name=$4,slug=$5,description=$6,updated_at=$7
			FROM stores own WHERE p.id=$1 AND p.store_id=own.id AND own.seller_id=$2 RETURNING p.*
		)
		SELECT `+productSelect+` FROM changed p JOIN stores s ON s.id=p.store_id JOIN categories c ON c.id=p.category_id`,
		value.ID, sellerID, value.Category.ID, value.Name, value.Slug, value.Description, value.UpdatedAt))
	if err != nil {
		return Product{}, mapWriteError(err)
	}
	if err := insertAudit(ctx, tx, actorID, "product.updated", "product", updated.ID, updated.UpdatedAt); err != nil {
		return Product{}, err
	}
	if err := insertSearchOutbox(ctx, tx, updated); err != nil {
		return Product{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, fmt.Errorf("commit update product: %w", err)
	}
	return r.loadDetails(ctx, updated)
}

func (r *PostgresRepository) AddVariant(ctx context.Context, productID string, value Variant, actorID string) (Variant, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Variant{}, fmt.Errorf("begin create variant: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attributes, err := json.Marshal(value.Attributes)
	if err != nil {
		return Variant{}, domain.ErrInvalid
	}
	created, err := scanVariant(tx.QueryRow(ctx, `
		INSERT INTO product_variants (id,product_id,sku,name,attributes,price_minor,currency,stock,active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,true)
		RETURNING id::text,sku,name,attributes,price_minor,currency,stock,active`,
		value.ID, productID, value.SKU, value.Name, attributes, value.PriceMinor, value.Currency, value.Stock))
	if err != nil {
		return Variant{}, mapWriteError(err)
	}
	now := time.Now().UTC()
	if value.Stock > 0 {
		if err := database.InsertInventoryLedger(ctx, tx, database.LedgerEntry{VariantID: value.ID, ActorID: actorID,
			Delta: value.Stock, ResultingStock: value.Stock, Reason: "initial stock", At: now}); err != nil {
			return Variant{}, fmt.Errorf("record initial inventory: %w", err)
		}
	}
	if err := insertAudit(ctx, tx, actorID, "variant.created", "product", productID, now); err != nil {
		return Variant{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Variant{}, fmt.Errorf("commit create variant: %w", err)
	}
	return created, nil
}

func (r *PostgresRepository) Publish(ctx context.Context, productID, sellerID string, now time.Time) (Product, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Product{}, fmt.Errorf("begin publish product: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var current string
	if err := tx.QueryRow(ctx, `
		SELECT p.status::text
		FROM products p JOIN stores s ON s.id=p.store_id
		WHERE p.id=$1 AND s.seller_id=$2
		FOR UPDATE OF p,s`, productID, sellerID).Scan(&current); errors.Is(err, pgx.ErrNoRows) {
		return Product{}, domain.ErrNotFound
	} else if err != nil {
		return Product{}, fmt.Errorf("lock product for publish: %w", err)
	}
	if current != "draft" && current != "archived" {
		return Product{}, domain.ErrConflict
	}
	updated, err := scanProduct(tx.QueryRow(ctx, `
		WITH changed AS (
			UPDATE products p SET status='published',updated_at=$2
			FROM stores own WHERE p.id=$1 AND p.store_id=own.id AND own.seller_id=$3 AND own.status='approved'
			AND p.status IN ('draft','archived')
			AND EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id=p.id AND v.active AND v.stock>0)
			AND EXISTS (SELECT 1 FROM product_images i WHERE i.product_id=p.id)
			RETURNING p.*
		)
		SELECT `+productSelect+` FROM changed p JOIN stores s ON s.id=p.store_id JOIN categories c ON c.id=p.category_id`, productID, now, sellerID))
	if errors.Is(err, domain.ErrNotFound) {
		return Product{}, domain.ErrConflict
	}
	if err != nil {
		return Product{}, err
	}
	if err := insertAuditMetadata(ctx, tx, sellerID, "product.status.published", "product", productID,
		map[string]any{"from": current, "to": "published"}, now); err != nil {
		return Product{}, err
	}
	if err := insertSearchOutbox(ctx, tx, updated); err != nil {
		return Product{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, fmt.Errorf("commit publish product: %w", err)
	}
	return r.loadDetails(ctx, updated)
}

func (r *PostgresRepository) Archive(ctx context.Context, productID, sellerID string, now time.Time) (Product, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Product{}, fmt.Errorf("begin archive product: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	updated, err := scanProduct(tx.QueryRow(ctx, `
		WITH changed AS (
			UPDATE products p SET status='archived',updated_at=$3
			FROM stores own
			WHERE p.id=$1 AND p.store_id=own.id AND own.seller_id=$2 AND p.status='published'
			RETURNING p.*
		)
		SELECT `+productSelect+` FROM changed p JOIN stores s ON s.id=p.store_id JOIN categories c ON c.id=p.category_id`,
		productID, sellerID, now))
	if errors.Is(err, domain.ErrNotFound) {
		return Product{}, domain.ErrConflict
	}
	if err != nil {
		return Product{}, err
	}
	if err := insertAuditMetadata(ctx, tx, sellerID, "product.status.archived", "product", productID,
		map[string]any{"from": "published", "to": "archived"}, now); err != nil {
		return Product{}, err
	}
	if err := insertSearchOutbox(ctx, tx, updated); err != nil {
		return Product{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, fmt.Errorf("commit archive product: %w", err)
	}
	return r.loadDetails(ctx, updated)
}

func (r *PostgresRepository) AdjustInventory(ctx context.Context, variantID, sellerID string, delta int, reason, actorID string, now time.Time) (Variant, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Variant{}, fmt.Errorf("begin adjust inventory: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	updated, err := scanVariant(tx.QueryRow(ctx, `
		UPDATE product_variants v SET stock=v.stock+$3,updated_at=$4
		FROM products p,stores s WHERE v.id=$1 AND v.product_id=p.id AND p.store_id=s.id AND s.seller_id=$2 AND v.stock+$3>=0
		RETURNING v.id::text,v.sku,v.name,v.attributes,v.price_minor,v.currency,v.stock,v.active`, variantID, sellerID, delta, now))
	if errors.Is(err, domain.ErrNotFound) {
		return Variant{}, domain.ErrConflict
	}
	if err != nil {
		return Variant{}, err
	}
	if err := database.InsertInventoryLedger(ctx, tx, database.LedgerEntry{VariantID: variantID, ActorID: actorID,
		Delta: delta, ResultingStock: updated.Stock, Reason: reason, At: now}); err != nil {
		return Variant{}, fmt.Errorf("record inventory adjustment: %w", err)
	}
	if err := insertAudit(ctx, tx, actorID, "inventory.adjusted", "product_variant", variantID, now); err != nil {
		return Variant{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Variant{}, fmt.Errorf("commit inventory adjustment: %w", err)
	}
	return updated, nil
}
