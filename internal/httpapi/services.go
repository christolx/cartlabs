package httpapi

import (
	"context"
	"time"

	"github.com/christolx/cartlabs/internal/catalog"
	"github.com/christolx/cartlabs/internal/identity"
	"github.com/christolx/cartlabs/internal/purchase"
	marketstore "github.com/christolx/cartlabs/internal/store"
)

type ReadinessChecker interface {
	Check(context.Context) (map[string]string, bool)
}

type IdentityService interface {
	Login(ctx context.Context, email, password string) (identity.Session, string, error)
	DemoLogin(ctx context.Context, role identity.Role) (identity.Session, string, error)
	Refresh(ctx context.Context, raw string) (identity.Session, string, error)
	Logout(ctx context.Context, raw string) error
	Authenticate(ctx context.Context, raw string) (identity.Principal, error)
	User(ctx context.Context, principal identity.Principal) (identity.User, error)
	ListUsers(ctx context.Context, principal identity.Principal) ([]identity.AdminUser, error)
	UpdateUserStatus(ctx context.Context, principal identity.Principal, userID, status, reason string) (identity.AdminUser, error)
}

type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

type StoreService interface {
	GetOwn(ctx context.Context, principal identity.Principal) (marketstore.Store, error)
	Create(ctx context.Context, principal identity.Principal, input marketstore.Input) (marketstore.Store, error)
	Update(ctx context.Context, principal identity.Principal, input marketstore.Input) (marketstore.Store, error)
	ListForAdmin(ctx context.Context, principal identity.Principal) ([]marketstore.Store, error)
	Moderate(ctx context.Context, principal identity.Principal, id, status, note string) (marketstore.Store, error)
	FindPublic(ctx context.Context, slug string) (marketstore.Profile, error)
}

type CatalogService interface {
	Categories(ctx context.Context) ([]catalog.Category, error)
	ListOwn(ctx context.Context, principal identity.Principal) ([]catalog.Product, error)
	FindOwn(ctx context.Context, principal identity.Principal, productID string) (catalog.Product, error)
	Create(ctx context.Context, principal identity.Principal, input catalog.ProductInput) (catalog.Product, error)
	Update(ctx context.Context, principal identity.Principal, productID string, input catalog.ProductInput) (catalog.Product, error)
	AddVariant(ctx context.Context, principal identity.Principal, productID string, input catalog.VariantInput) (catalog.Variant, error)
	AddImage(ctx context.Context, principal identity.Principal, productID string, input catalog.ImageInput) (catalog.ProductImage, error)
	ReplaceImage(ctx context.Context, principal identity.Principal, productID, imageID string, input catalog.ImageReplacementInput) (catalog.ProductImage, error)
	DeleteImage(ctx context.Context, principal identity.Principal, productID, imageID string) error
	Publish(ctx context.Context, principal identity.Principal, productID string) (catalog.Product, error)
	Archive(ctx context.Context, principal identity.Principal, productID string) (catalog.Product, error)
	AdjustInventory(ctx context.Context, principal identity.Principal, variantID string, delta int, reason string) (catalog.Variant, error)
	ListForAdmin(ctx context.Context, principal identity.Principal) ([]catalog.Product, error)
	UpdateStatus(ctx context.Context, principal identity.Principal, productID, status, reason string) (catalog.Product, error)
	ListPublic(ctx context.Context, filters catalog.Filters) (catalog.Page, error)
	FindPublic(ctx context.Context, slug string) (catalog.Product, error)
}

type PurchaseService interface {
	Cart(ctx context.Context, principal identity.Principal) (purchase.Cart, error)
	SetCartItem(ctx context.Context, principal identity.Principal, variantID string, quantity int) (purchase.Cart, error)
	RemoveCartItem(ctx context.Context, principal identity.Principal, variantID string) (purchase.Cart, error)
	Checkout(ctx context.Context, principal identity.Principal, idempotencyKey string) (purchase.Purchase, error)
	ListPurchases(ctx context.Context, principal identity.Principal) ([]purchase.Purchase, error)
	Purchase(ctx context.Context, principal identity.Principal, purchaseID string) (purchase.Purchase, error)
	SellerOrders(ctx context.Context, principal identity.Principal) ([]purchase.SellerOrder, error)
	ConfirmPayment(ctx context.Context, principal identity.Principal, purchaseID, outcome string) (purchase.Purchase, error)
	HandleWebhook(ctx context.Context, payload []byte, signature string) error
	Notifications(ctx context.Context, principal identity.Principal) ([]purchase.Notification, error)
	UpdateSellerOrder(ctx context.Context, principal identity.Principal, orderID, status, reason string) (purchase.SellerOrder, error)
	CancelPurchase(ctx context.Context, principal identity.Principal, purchaseID, reason string) (purchase.Purchase, error)
	CreateReview(ctx context.Context, principal identity.Principal, input purchase.ReviewInput) (purchase.Review, error)
	Reviews(ctx context.Context, productSlug string) (purchase.ReviewSummary, error)
	AdminOverview(ctx context.Context, principal identity.Principal) (purchase.AdminOverview, error)
	AuditEvents(ctx context.Context, principal identity.Principal) ([]purchase.AuditEvent, error)
}
