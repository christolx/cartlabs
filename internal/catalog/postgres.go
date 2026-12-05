package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/christolx/cartlabs/internal/database"
	"github.com/christolx/cartlabs/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

type rowScanner interface{ Scan(...any) error }

// productJoins attaches the store and category every product row selects.
const productJoins = `JOIN stores s ON s.id=p.store_id JOIN categories c ON c.id=p.category_id`

const productSelect = `
	p.id::text,p.store_id::text,s.name,s.slug,c.id::text,c.name,c.slug,p.name,p.slug,p.description,
	p.status::text,p.created_at,p.updated_at`

func scanProduct(row rowScanner) (Product, error) {
	var value Product
	err := row.Scan(&value.ID, &value.StoreID, &value.StoreName, &value.StoreSlug, &value.Category.ID, &value.Category.Name,
		&value.Category.Slug, &value.Name, &value.Slug, &value.Description, &value.Status,
		&value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, domain.ErrNotFound
	}
	if err != nil {
		return Product{}, fmt.Errorf("scan product: %w", err)
	}
	value.Variants = []Variant{}
	value.Images = []ProductImage{}
	return value, nil
}

func scanVariant(row rowScanner) (Variant, error) {
	var value Variant
	var attributes []byte
	err := row.Scan(&value.ID, &value.SKU, &value.Name, &attributes, &value.PriceMinor, &value.Currency, &value.Stock, &value.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return Variant{}, domain.ErrNotFound
	}
	if err != nil {
		return Variant{}, fmt.Errorf("scan variant: %w", err)
	}
	if err := json.Unmarshal(attributes, &value.Attributes); err != nil {
		return Variant{}, fmt.Errorf("decode variant attributes: %w", err)
	}
	return value, nil
}

func scanProductWithEnforcement(row rowScanner) (Product, error) {
	var value Product
	err := row.Scan(&value.ID, &value.StoreID, &value.StoreName, &value.StoreSlug, &value.Category.ID, &value.Category.Name,
		&value.Category.Slug, &value.Name, &value.Slug, &value.Description, &value.Status, &value.CreatedAt, &value.UpdatedAt,
		&value.EnforcementReason, &value.EnforcedAt, &value.EnforcedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, domain.ErrNotFound
	}
	if err != nil {
		return Product{}, fmt.Errorf("scan admin product: %w", err)
	}
	value.Variants = []Variant{}
	value.Images = []ProductImage{}
	return value, nil
}

func (r *PostgresRepository) listProducts(ctx context.Context, query string, args ...any) ([]Product, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	items := make([]Product, 0)
	for rows.Next() {
		item, err := scanProduct(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for index := range items {
		items[index], err = r.loadDetails(ctx, items[index])
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (r *PostgresRepository) loadDetails(ctx context.Context, value Product) (Product, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text,sku,name,attributes,price_minor,currency,stock,active FROM product_variants WHERE product_id=$1 ORDER BY created_at,id`, value.ID)
	if err != nil {
		return Product{}, fmt.Errorf("list variants: %w", err)
	}
	for rows.Next() {
		variant, err := scanVariant(rows)
		if err != nil {
			rows.Close()
			return Product{}, err
		}
		value.Variants = append(value.Variants, variant)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Product{}, err
	}
	rows.Close()
	imageRows, err := r.pool.Query(ctx, `SELECT id::text,url,alt_text,position FROM product_images WHERE product_id=$1 ORDER BY position,id`, value.ID)
	if err != nil {
		return Product{}, fmt.Errorf("list images: %w", err)
	}
	defer imageRows.Close()
	for imageRows.Next() {
		var image ProductImage
		if err := imageRows.Scan(&image.ID, &image.URL, &image.AltText, &image.Position); err != nil {
			return Product{}, err
		}
		value.Images = append(value.Images, image)
	}
	return value, imageRows.Err()
}

func insertSearchOutbox(ctx context.Context, tx pgx.Tx, product Product) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generate search event ID: %w", err)
	}
	payload, err := json.Marshal(map[string]any{
		"productId": product.ID, "name": product.Name, "description": product.Description,
		"categorySlug": product.Category.Slug, "updatedAt": product.UpdatedAt,
	})
	if err != nil {
		return fmt.Errorf("encode search event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO outbox_events (id,aggregate_type,aggregate_id,event_type,payload,occurred_at)
		VALUES ($1,'catalog',$2,'catalog.search.upsert.v1',$3,$4)`, id.String(), product.ID, payload, product.UpdatedAt); err != nil {
		return fmt.Errorf("insert search event: %w", err)
	}
	return nil
}

func nullableText(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func insertAudit(ctx context.Context, tx database.Execer, actorID, action, resourceType, resourceID string, now time.Time) error {
	return insertAuditMetadata(ctx, tx, actorID, action, resourceType, resourceID, map[string]any{}, now)
}

func insertAuditMetadata(ctx context.Context, tx database.Execer, actorID, action, resourceType, resourceID string, metadata map[string]any, now time.Time) error {
	return database.InsertAudit(ctx, tx, database.AuditEntry{ActorID: actorID, Action: action, ResourceType: resourceType, ResourceID: resourceID, Metadata: metadata, At: now})
}

func mapWriteError(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return err
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return domain.ErrConflict
		case "23503", "23514", "22P02":
			return domain.ErrInvalid
		}
	}
	return err
}
