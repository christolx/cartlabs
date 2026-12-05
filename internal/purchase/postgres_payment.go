package purchase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/christolx/cartlabs/internal/domain"
	"github.com/jackc/pgx/v5"
)

func (r *PostgresRepository) AttachPaymentIntent(ctx context.Context, purchaseID, intentID string, now time.Time) (Purchase, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE purchases SET payment_intent_id=$2,updated_at=$3
		WHERE id=$1 AND status='pending_payment' AND (payment_intent_id IS NULL OR payment_intent_id=$2)`, purchaseID, intentID, now)
	if err != nil {
		return Purchase{}, fmt.Errorf("attach payment intent: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Purchase{}, domain.ErrConflict
	}
	return loadPurchase(ctx, r.pool, purchaseID)
}

func (r *PostgresRepository) FailPaymentSetup(ctx context.Context, purchaseID string, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin payment setup failure: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var buyerID, reference, status string
	err = tx.QueryRow(ctx, `SELECT buyer_id::text,reference,status::text FROM purchases WHERE id=$1 FOR UPDATE`, purchaseID).
		Scan(&buyerID, &reference, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock failed purchase: %w", err)
	}
	if status != StatusPendingPayment {
		return nil
	}
	if err := endPendingPurchase(ctx, tx, purchaseID, buyerID, reference, []string{buyerID}, endPaymentSetupFailed, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) HandlePaymentEvent(ctx context.Context, event PaymentEvent, now time.Time) (Purchase, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Purchase{}, fmt.Errorf("begin payment event: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var purchaseID, buyerID, reference, status, currency string
	var total int64
	err = tx.QueryRow(ctx, `
		SELECT id::text,buyer_id::text,reference,status::text,currency,total_minor
		FROM purchases WHERE payment_intent_id=$1 AND reference=$2 FOR UPDATE`, event.Data.IntentID, event.Data.Reference).
		Scan(&purchaseID, &buyerID, &reference, &status, &currency, &total)
	if errors.Is(err, pgx.ErrNoRows) {
		return Purchase{}, domain.ErrNotFound
	}
	if err != nil {
		return Purchase{}, fmt.Errorf("lock webhook purchase: %w", err)
	}
	if total != event.Data.AmountMinor || currency != event.Data.Currency {
		return Purchase{}, domain.ErrInvalid
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO payment_events (event_id,payment_intent_id,event_type,payload,received_at)
		VALUES ($1,$2,$3,$4,$5) ON CONFLICT (event_id) DO NOTHING`, event.ID, event.Data.IntentID, event.Type, event.Payload, now)
	if err != nil {
		return Purchase{}, fmt.Errorf("record payment event: %w", err)
	}
	if tag.RowsAffected() == 0 || status != StatusPendingPayment {
		result, loadErr := loadPurchase(ctx, tx, purchaseID)
		if loadErr != nil {
			return Purchase{}, loadErr
		}
		if err := tx.Commit(ctx); err != nil {
			return Purchase{}, fmt.Errorf("commit duplicate payment event: %w", err)
		}
		return result, nil
	}
	recipients, err := purchaseRecipients(ctx, tx, purchaseID)
	if err != nil {
		return Purchase{}, err
	}
	if event.Type == "payment.succeeded" {
		if _, err := tx.Exec(ctx, `UPDATE purchases SET status='paid',payment_status='succeeded',updated_at=$2 WHERE id=$1`, purchaseID, now); err != nil {
			return Purchase{}, fmt.Errorf("mark purchase paid: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE seller_orders SET status='paid',updated_at=$2 WHERE purchase_id=$1`, purchaseID, now); err != nil {
			return Purchase{}, fmt.Errorf("mark seller orders paid: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE inventory_reservations SET status='converted',resolved_at=$2 WHERE purchase_id=$1 AND status='active'`, purchaseID, now); err != nil {
			return Purchase{}, fmt.Errorf("convert reservations: %w", err)
		}
		if err := insertOutbox(ctx, tx, purchaseID, "purchase.paid", map[string]any{
			"purchaseId": purchaseID, "reference": reference, "status": StatusPaid, "recipientIds": recipients,
		}, now); err != nil {
			return Purchase{}, err
		}
	} else {
		if err := endPendingPurchase(ctx, tx, purchaseID, buyerID, reference, recipients, endPaymentFailed, now); err != nil {
			return Purchase{}, err
		}
	}
	result, err := loadPurchase(ctx, tx, purchaseID)
	if err != nil {
		return Purchase{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Purchase{}, fmt.Errorf("commit payment event: %w", err)
	}
	return result, nil
}
