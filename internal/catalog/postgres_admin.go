package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/christolx/cartlabs/internal/domain"
	"github.com/jackc/pgx/v5"
)

func (r *PostgresRepository) ListForAdmin(ctx context.Context) ([]Product, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+productSelect+`,COALESCE(enforcement.reason,''),enforcement.created_at,enforcement.actor_name
		FROM products p
		JOIN stores s ON s.id=p.store_id
		JOIN categories c ON c.id=p.category_id
		LEFT JOIN LATERAL (
			SELECT ae.metadata->>'reason' AS reason,ae.created_at,u.display_name AS actor_name
			FROM audit_log ae
			JOIN users u ON u.id=ae.actor_id
			WHERE ae.resource_type='product' AND ae.resource_id=p.id AND ae.action='product.status.suspended'
			ORDER BY ae.created_at DESC,ae.id DESC LIMIT 1
		) enforcement ON true
		WHERE p.status IN ('published','suspended')
		ORDER BY COALESCE(enforcement.created_at,p.updated_at) DESC,p.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list admin products: %w", err)
	}
	items := make([]Product, 0)
	for rows.Next() {
		item, scanErr := scanProductWithEnforcement(rows)
		if scanErr != nil {
			rows.Close()
			return nil, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for index := range items {
		items[index], err = r.loadDetails(ctx, items[index])
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (r *PostgresRepository) UpdateStatus(ctx context.Context, productID, status, reason, actorID string, now time.Time) (Product, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Product{}, fmt.Errorf("begin update product status: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var current string
	if err := tx.QueryRow(ctx, `
		SELECT p.status::text
		FROM products p JOIN stores s ON s.id=p.store_id
		WHERE p.id=$1
		FOR UPDATE OF p,s`, productID).Scan(&current); errors.Is(err, pgx.ErrNoRows) {
		return Product{}, domain.ErrNotFound
	} else if err != nil {
		return Product{}, fmt.Errorf("lock product status: %w", err)
	}
	if status == "suspended" && current != "published" || status == "published" && current != "suspended" {
		return Product{}, domain.ErrConflict
	}
	updated, err := scanProduct(tx.QueryRow(ctx, `
		WITH changed AS (
			UPDATE products p SET status=$2::product_status,updated_at=$3
			WHERE p.id=$1
			AND ($2::text='suspended' OR (
				$2::text='published'
				AND EXISTS (SELECT 1 FROM stores own WHERE own.id=p.store_id AND own.status='approved')
				AND EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id=p.id AND v.active AND v.stock>0)
				AND EXISTS (SELECT 1 FROM product_images i WHERE i.product_id=p.id)
			))
			RETURNING p.*
		)
		SELECT `+productSelect+` FROM changed p JOIN stores s ON s.id=p.store_id JOIN categories c ON c.id=p.category_id`, productID, status, now))
	if errors.Is(err, domain.ErrNotFound) {
		return Product{}, domain.ErrConflict
	}
	if err != nil {
		return Product{}, err
	}
	if err := insertAuditMetadata(ctx, tx, actorID, "product.status."+status, "product", productID,
		map[string]any{"from": current, "to": status, "reason": reason}, now); err != nil {
		return Product{}, err
	}
	if err := insertSearchOutbox(ctx, tx, updated); err != nil {
		return Product{}, err
	}
	if err := tx.QueryRow(ctx, `
		SELECT
			COALESCE((SELECT ae.metadata->>'reason' FROM audit_log ae WHERE ae.resource_type='product' AND ae.resource_id=$1 AND ae.action='product.status.suspended' ORDER BY ae.created_at DESC,ae.id DESC LIMIT 1),''),
			(SELECT ae.created_at FROM audit_log ae WHERE ae.resource_type='product' AND ae.resource_id=$1 AND ae.action='product.status.suspended' ORDER BY ae.created_at DESC,ae.id DESC LIMIT 1),
			(SELECT u.display_name FROM audit_log ae JOIN users u ON u.id=ae.actor_id WHERE ae.resource_type='product' AND ae.resource_id=$1 AND ae.action='product.status.suspended' ORDER BY ae.created_at DESC,ae.id DESC LIMIT 1)`,
		productID).Scan(&updated.EnforcementReason, &updated.EnforcedAt, &updated.EnforcedBy); err != nil {
		return Product{}, fmt.Errorf("load enforcement context: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, fmt.Errorf("commit product status: %w", err)
	}
	return r.loadDetails(ctx, updated)
}
