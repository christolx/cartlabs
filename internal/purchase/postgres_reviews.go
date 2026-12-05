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

func (r *PostgresRepository) CreateReview(ctx context.Context, buyerID string, input ReviewInput, now time.Time) (Review, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Review{}, fmt.Errorf("begin review: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var productID string
	err = tx.QueryRow(ctx, `
		SELECT pi.product_id::text FROM purchase_items pi
		JOIN seller_orders so ON so.id=pi.seller_order_id JOIN purchases p ON p.id=so.purchase_id
		WHERE pi.id=$1 AND p.buyer_id=$2 AND so.status='delivered'`, input.PurchaseItemID, buyerID).Scan(&productID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Review{}, domain.ErrForbidden
	}
	if err != nil {
		return Review{}, fmt.Errorf("authorize review: %w", err)
	}
	id, err := database.NewID()
	if err != nil {
		return Review{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO reviews (id,buyer_id,purchase_item_id,product_id,rating,title,body,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$8)`, id, buyerID, input.PurchaseItemID, productID, input.Rating, input.Title, input.Body, now)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return Review{}, domain.ErrConflict
		}
		return Review{}, fmt.Errorf("create review: %w", err)
	}
	if err := insertAudit(ctx, tx, buyerID, "review.created", "review", id,
		map[string]any{"productId": productID, "purchaseItemId": input.PurchaseItemID, "rating": input.Rating}, now); err != nil {
		return Review{}, err
	}
	result, err := loadReview(ctx, tx, id)
	if err != nil {
		return Review{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Review{}, fmt.Errorf("commit review: %w", err)
	}
	return result, nil
}

func loadReview(ctx context.Context, db queryer, id string) (Review, error) {
	var result Review
	err := db.QueryRow(ctx, `SELECT r.id::text,r.buyer_id::text,u.display_name,r.purchase_item_id::text,r.product_id::text,
		r.rating,r.title,r.body,r.created_at,r.updated_at FROM reviews r JOIN users u ON u.id=r.buyer_id WHERE r.id=$1`, id).
		Scan(&result.ID, &result.BuyerID, &result.BuyerName, &result.PurchaseItemID, &result.ProductID,
			&result.Rating, &result.Title, &result.Body, &result.CreatedAt, &result.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Review{}, domain.ErrNotFound
	}
	if err != nil {
		return Review{}, fmt.Errorf("load review: %w", err)
	}
	return result, nil
}

func (r *PostgresRepository) ReviewsByProductSlug(ctx context.Context, slug string) (ReviewSummary, error) {
	var productID string
	if err := r.pool.QueryRow(ctx, `
		SELECT p.id::text FROM products p JOIN stores s ON s.id=p.store_id
		WHERE p.slug=$1 AND p.status='published' AND s.status='approved'`, slug).Scan(&productID); errors.Is(err, pgx.ErrNoRows) {
		return ReviewSummary{}, domain.ErrNotFound
	} else if err != nil {
		return ReviewSummary{}, fmt.Errorf("find reviewed product: %w", err)
	}
	rows, err := r.pool.Query(ctx, `SELECT r.id::text,r.buyer_id::text,u.display_name,r.purchase_item_id::text,r.product_id::text,
		r.rating,r.title,r.body,r.created_at,r.updated_at FROM reviews r JOIN users u ON u.id=r.buyer_id
		WHERE r.product_id=$1 ORDER BY r.created_at DESC`, productID)
	if err != nil {
		return ReviewSummary{}, fmt.Errorf("list reviews: %w", err)
	}
	defer rows.Close()
	result := ReviewSummary{Items: []Review{}}
	var ratingTotal int
	for rows.Next() {
		var item Review
		if err := rows.Scan(&item.ID, &item.BuyerID, &item.BuyerName, &item.PurchaseItemID, &item.ProductID,
			&item.Rating, &item.Title, &item.Body, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return ReviewSummary{}, fmt.Errorf("scan review: %w", err)
		}
		result.Items = append(result.Items, item)
		ratingTotal += item.Rating
	}
	if err := rows.Err(); err != nil {
		return ReviewSummary{}, fmt.Errorf("iterate reviews: %w", err)
	}
	result.Count = len(result.Items)
	if result.Count > 0 {
		result.Average = float64(ratingTotal) / float64(result.Count)
	}
	return result, nil
}
