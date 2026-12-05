package purchase

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/christolx/cartlabs/internal/domain"
	"github.com/christolx/cartlabs/internal/identity"
	"github.com/google/uuid"
)

// Purchase and seller-order states, as stored in the purchase_status and
// seller_order_status enums.
const (
	StatusPendingPayment = "pending_payment"
	StatusPaid           = "paid"
	StatusPaymentFailed  = "payment_failed"
	StatusExpired        = "expired"
	StatusProcessing     = "processing"
	StatusShipped        = "shipped"
	StatusDelivered      = "delivered"
	StatusCancelled      = "cancelled"
)

type Repository interface {
	Cart(ctx context.Context, buyerID string) (Cart, error)
	SetCartItem(ctx context.Context, buyerID, variantID string, quantity int, now time.Time) (Cart, error)
	RemoveCartItem(ctx context.Context, buyerID, variantID string, now time.Time) (Cart, error)
	Checkout(ctx context.Context, buyerID, idempotencyKey string, now, expiresAt time.Time) (Purchase, bool, error)
	AttachPaymentIntent(ctx context.Context, purchaseID, intentID string, now time.Time) (Purchase, error)
	FailPaymentSetup(ctx context.Context, purchaseID string, now time.Time) error
	ListPurchases(ctx context.Context, buyerID string) ([]Purchase, error)
	FindPurchase(ctx context.Context, buyerID, purchaseID string) (Purchase, error)
	ListSellerOrders(ctx context.Context, sellerID string) ([]SellerOrder, error)
	HandlePaymentEvent(ctx context.Context, event PaymentEvent, now time.Time) (Purchase, error)
	ListNotifications(ctx context.Context, userID string) ([]Notification, error)
	ExpireReservations(ctx context.Context, now time.Time) (int, error)
	UpdateSellerOrder(ctx context.Context, sellerID, orderID, target, reason string, now time.Time) (SellerOrder, error)
	CancelPurchase(ctx context.Context, buyerID, purchaseID, reason string, now time.Time) (Purchase, error)
	CreateReview(ctx context.Context, buyerID string, input ReviewInput, now time.Time) (Review, error)
	ReviewsByProductSlug(ctx context.Context, slug string) (ReviewSummary, error)
	AdminOverview(ctx context.Context) (AdminOverview, error)
	AuditEvents(ctx context.Context) ([]AuditEvent, error)
}

type PaymentProvider interface {
	CreateIntent(ctx context.Context, input PaymentIntentRequest) (PaymentIntent, error)
	CompleteIntent(ctx context.Context, intentID, outcome string) error
}

type Config struct {
	WebhookSecret  []byte
	WebhookURL     string
	ReservationTTL time.Duration
	DemoMode       bool
	Now            func() time.Time
}

type Service struct {
	repository     Repository
	provider       PaymentProvider
	webhookSecret  []byte
	webhookURL     string
	reservationTTL time.Duration
	demoMode       bool
	now            func() time.Time
}

func NewService(repository Repository, provider PaymentProvider, cfg Config) (*Service, error) {
	if repository == nil {
		return nil, fmt.Errorf("purchase repository is required")
	}
	if len(cfg.WebhookSecret) < 32 {
		return nil, fmt.Errorf("payment webhook secret must contain at least 32 bytes")
	}
	if strings.TrimSpace(cfg.WebhookURL) == "" {
		return nil, fmt.Errorf("payment webhook URL is required")
	}
	if cfg.ReservationTTL <= 0 {
		cfg.ReservationTTL = 15 * time.Minute
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Service{repository: repository, provider: provider, webhookSecret: cfg.WebhookSecret,
		webhookURL: cfg.WebhookURL, reservationTTL: cfg.ReservationTTL, demoMode: cfg.DemoMode, now: cfg.Now}, nil
}

func (s *Service) Cart(ctx context.Context, principal identity.Principal) (Cart, error) {
	if !principal.Require(identity.RoleBuyer) {
		return Cart{}, domain.ErrForbidden
	}
	return s.repository.Cart(ctx, principal.UserID)
}

func (s *Service) SetCartItem(ctx context.Context, principal identity.Principal, variantID string, quantity int) (Cart, error) {
	if !principal.Require(identity.RoleBuyer) {
		return Cart{}, domain.ErrForbidden
	}
	if _, err := uuid.Parse(variantID); err != nil || quantity < 1 || quantity > 99 {
		return Cart{}, domain.ErrInvalid
	}
	return s.repository.SetCartItem(ctx, principal.UserID, variantID, quantity, s.now().UTC())
}

func (s *Service) RemoveCartItem(ctx context.Context, principal identity.Principal, variantID string) (Cart, error) {
	if !principal.Require(identity.RoleBuyer) {
		return Cart{}, domain.ErrForbidden
	}
	if _, err := uuid.Parse(variantID); err != nil {
		return Cart{}, domain.ErrInvalid
	}
	return s.repository.RemoveCartItem(ctx, principal.UserID, variantID, s.now().UTC())
}

func (s *Service) Checkout(ctx context.Context, principal identity.Principal, idempotencyKey string) (Purchase, error) {
	if !principal.Require(identity.RoleBuyer) {
		return Purchase{}, domain.ErrForbidden
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if len(idempotencyKey) < 8 || len(idempotencyKey) > 128 || strings.ContainsAny(idempotencyKey, "\r\n") {
		return Purchase{}, domain.ErrInvalid
	}
	now := s.now().UTC()
	result, created, err := s.repository.Checkout(ctx, principal.UserID, idempotencyKey, now, now.Add(s.reservationTTL))
	if err != nil || !created {
		return result, err
	}
	if s.provider == nil {
		_ = s.repository.FailPaymentSetup(ctx, result.ID, now)
		return Purchase{}, domain.ErrUnavailable
	}
	intent, err := s.provider.CreateIntent(ctx, PaymentIntentRequest{Reference: result.Reference, AmountMinor: result.TotalMinor,
		Currency: result.Currency, WebhookURL: s.webhookURL})
	if err != nil {
		_ = s.repository.FailPaymentSetup(ctx, result.ID, now)
		return Purchase{}, domain.ErrUnavailable
	}
	if intent.Reference != result.Reference || intent.AmountMinor != result.TotalMinor || intent.Currency != result.Currency || intent.ID == "" {
		_ = s.repository.FailPaymentSetup(ctx, result.ID, now)
		return Purchase{}, domain.ErrUnavailable
	}
	return s.repository.AttachPaymentIntent(ctx, result.ID, intent.ID, now)
}

func (s *Service) ListPurchases(ctx context.Context, principal identity.Principal) ([]Purchase, error) {
	if !principal.Require(identity.RoleBuyer) {
		return nil, domain.ErrForbidden
	}
	return s.repository.ListPurchases(ctx, principal.UserID)
}

func (s *Service) Purchase(ctx context.Context, principal identity.Principal, purchaseID string) (Purchase, error) {
	if !principal.Require(identity.RoleBuyer) {
		return Purchase{}, domain.ErrForbidden
	}
	if _, err := uuid.Parse(purchaseID); err != nil {
		return Purchase{}, domain.ErrInvalid
	}
	return s.repository.FindPurchase(ctx, principal.UserID, purchaseID)
}

func (s *Service) SellerOrders(ctx context.Context, principal identity.Principal) ([]SellerOrder, error) {
	if !principal.Require(identity.RoleSeller) {
		return nil, domain.ErrForbidden
	}
	return s.repository.ListSellerOrders(ctx, principal.UserID)
}

func (s *Service) ConfirmPayment(ctx context.Context, principal identity.Principal, purchaseID, outcome string) (Purchase, error) {
	if !principal.Require(identity.RoleBuyer) {
		return Purchase{}, domain.ErrForbidden
	}
	if !s.demoMode {
		return Purchase{}, domain.ErrForbidden
	}
	outcome = strings.ToLower(strings.TrimSpace(outcome))
	if _, err := uuid.Parse(purchaseID); err != nil || outcome != "succeeded" && outcome != "failed" {
		return Purchase{}, domain.ErrInvalid
	}
	current, err := s.repository.FindPurchase(ctx, principal.UserID, purchaseID)
	if err != nil {
		return Purchase{}, err
	}
	if current.Status != StatusPendingPayment || current.PaymentIntentID == "" {
		return Purchase{}, domain.ErrConflict
	}
	if s.provider == nil {
		return Purchase{}, domain.ErrUnavailable
	}
	if err := s.provider.CompleteIntent(ctx, current.PaymentIntentID, outcome); err != nil {
		return Purchase{}, domain.ErrUnavailable
	}
	return s.repository.FindPurchase(ctx, principal.UserID, purchaseID)
}

func (s *Service) HandleWebhook(ctx context.Context, payload []byte, signature string) error {
	now := s.now().UTC()
	if err := VerifyWebhookSignature(s.webhookSecret, payload, signature, now, 5*time.Minute); err != nil {
		return domain.ErrUnauthorized
	}
	var event PaymentEvent
	decoderErr := json.Unmarshal(payload, &event)
	event.Payload = append([]byte(nil), payload...)
	if decoderErr != nil || event.ID == "" || event.Data.IntentID == "" || event.Data.Reference == "" ||
		event.Data.AmountMinor < 0 || event.Data.Currency != domain.Currency ||
		event.Type != "payment.succeeded" && event.Type != "payment.failed" || event.CreatedAt.IsZero() {
		return domain.ErrInvalid
	}
	_, err := s.repository.HandlePaymentEvent(ctx, event, now)
	return err
}

func (s *Service) Notifications(ctx context.Context, principal identity.Principal) ([]Notification, error) {
	if !principal.Require(identity.RoleBuyer, identity.RoleSeller) {
		return nil, domain.ErrForbidden
	}
	return s.repository.ListNotifications(ctx, principal.UserID)
}

func (s *Service) ExpireReservations(ctx context.Context) (int, error) {
	return s.repository.ExpireReservations(ctx, s.now().UTC())
}

func (s *Service) UpdateSellerOrder(ctx context.Context, principal identity.Principal, orderID, status, reason string) (SellerOrder, error) {
	if !principal.Require(identity.RoleSeller) {
		return SellerOrder{}, domain.ErrForbidden
	}
	status = strings.ToLower(strings.TrimSpace(status))
	reason = strings.TrimSpace(reason)
	if _, err := uuid.Parse(orderID); err != nil || status != StatusProcessing && status != StatusShipped && status != StatusDelivered && status != StatusCancelled || len(reason) > 500 {
		return SellerOrder{}, domain.ErrInvalid
	}
	if status == StatusCancelled && reason == "" {
		return SellerOrder{}, domain.ErrInvalid
	}
	return s.repository.UpdateSellerOrder(ctx, principal.UserID, orderID, status, reason, s.now().UTC())
}

func (s *Service) CancelPurchase(ctx context.Context, principal identity.Principal, purchaseID, reason string) (Purchase, error) {
	if !principal.Require(identity.RoleBuyer) {
		return Purchase{}, domain.ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if _, err := uuid.Parse(purchaseID); err != nil || len(reason) < 2 || len(reason) > 500 {
		return Purchase{}, domain.ErrInvalid
	}
	return s.repository.CancelPurchase(ctx, principal.UserID, purchaseID, reason, s.now().UTC())
}

func (s *Service) CreateReview(ctx context.Context, principal identity.Principal, input ReviewInput) (Review, error) {
	if !principal.Require(identity.RoleBuyer) {
		return Review{}, domain.ErrForbidden
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Body = strings.TrimSpace(input.Body)
	if _, err := uuid.Parse(input.PurchaseItemID); err != nil || input.Rating < 1 || input.Rating > 5 ||
		len(input.Title) < 1 || len(input.Title) > 120 || len(input.Body) < 1 || len(input.Body) > 2000 {
		return Review{}, domain.ErrInvalid
	}
	return s.repository.CreateReview(ctx, principal.UserID, input, s.now().UTC())
}

func (s *Service) Reviews(ctx context.Context, productSlug string) (ReviewSummary, error) {
	productSlug = strings.TrimSpace(productSlug)
	if productSlug == "" || len(productSlug) > 200 {
		return ReviewSummary{}, domain.ErrInvalid
	}
	return s.repository.ReviewsByProductSlug(ctx, productSlug)
}

func (s *Service) AdminOverview(ctx context.Context, principal identity.Principal) (AdminOverview, error) {
	if !principal.Require(identity.RoleAdmin) {
		return AdminOverview{}, domain.ErrForbidden
	}
	return s.repository.AdminOverview(ctx)
}

func (s *Service) AuditEvents(ctx context.Context, principal identity.Principal) ([]AuditEvent, error) {
	if !principal.Require(identity.RoleAdmin) {
		return nil, domain.ErrForbidden
	}
	return s.repository.AuditEvents(ctx)
}
