package purchase

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/christolx/cartlabs/internal/domain"
)

func (r *PostgresRepository) AdminOverview(ctx context.Context) (AdminOverview, error) {
	var result AdminOverview
	err := r.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM users),(SELECT count(*) FROM stores WHERE status='approved'),
		(SELECT count(*) FROM products p JOIN stores s ON s.id=p.store_id WHERE p.status='published' AND s.status='approved'),
		(SELECT count(*) FROM purchases),(SELECT count(*) FROM seller_orders WHERE status IN ('paid','processing','shipped')),
		(SELECT count(*) FROM seller_orders WHERE status='delivered'),
		COALESCE((SELECT sum(subtotal_minor) FROM seller_orders WHERE status IN ('paid','processing','shipped','delivered')),0)`).
		Scan(&result.Users, &result.ApprovedStores, &result.PublishedProducts, &result.Purchases,
			&result.ActiveSellerOrders, &result.DeliveredOrders, &result.GrossMerchandiseMinor)
	if err != nil {
		return AdminOverview{}, fmt.Errorf("load admin overview: %w", err)
	}
	result.Currency = domain.Currency
	return result, nil
}

func (r *PostgresRepository) AuditEvents(ctx context.Context) ([]AuditEvent, error) {
	rows, err := r.pool.Query(ctx, `SELECT ae.id::text,ae.actor_id::text,u.display_name,u.role::text,
		ae.action,ae.resource_type,ae.resource_id::text,ae.metadata,ae.created_at
		FROM audit_log ae JOIN users u ON u.id=ae.actor_id ORDER BY ae.created_at DESC,ae.id DESC LIMIT 100`)
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	defer rows.Close()
	result := []AuditEvent{}
	for rows.Next() {
		var event AuditEvent
		var raw []byte
		if err := rows.Scan(&event.ID, &event.ActorID, &event.ActorName, &event.ActorRole, &event.Action,
			&event.ResourceType, &event.ResourceID, &raw, &event.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan audit event: %w", err)
		}
		if err := json.Unmarshal(raw, &event.Data); err != nil {
			return nil, fmt.Errorf("decode audit event: %w", err)
		}
		result = append(result, event)
	}
	return result, rows.Err()
}
