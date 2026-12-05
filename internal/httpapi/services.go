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
	Login(context.Context, string, string) (identity.Session, string, error)
	DemoLogin(context.Context, identity.Role) (identity.Session, string, error)
	Refresh(context.Context, string) (identity.Session, string, error)
	Logout(context.Context, string) error
	Authenticate(context.Context, string) (identity.Principal, error)
	User(context.Context, identity.Principal) (identity.User, error)
	ListUsers(context.Context, identity.Principal) ([]identity.AdminUser, error)
	UpdateUserStatus(context.Context, identity.Principal, string, string, string) (identity.AdminUser, error)
}

type RateLimiter interface {
	Allow(context.Context, string, int, time.Duration) (bool, error)
}

type StoreService interface {
	GetOwn(context.Context, identity.Principal) (marketstore.Store, error)
	Create(context.Context, identity.Principal, marketstore.Input) (marketstore.Store, error)
	Update(context.Context, identity.Principal, marketstore.Input) (marketstore.Store, error)
	ListForAdmin(context.Context, identity.Principal) ([]marketstore.Store, error)
	Moderate(context.Context, identity.Principal, string, string, string) (marketstore.Store, error)
	FindPublic(context.Context, string) (marketstore.Profile, error)
}

type CatalogService interface {
	Categories(context.Context) ([]catalog.Category, error)
	ListOwn(context.Context, identity.Principal) ([]catalog.Product, error)
	FindOwn(context.Context, identity.Principal, string) (catalog.Product, error)
	Create(context.Context, identity.Principal, catalog.ProductInput) (catalog.Product, error)
	Update(context.Context, identity.Principal, string, catalog.ProductInput) (catalog.Product, error)
	AddVariant(context.Context, identity.Principal, string, catalog.VariantInput) (catalog.Variant, error)
	AddImage(context.Context, identity.Principal, string, catalog.ImageInput) (catalog.ProductImage, error)
	ReplaceImage(context.Context, identity.Principal, string, string, catalog.ImageReplacementInput) (catalog.ProductImage, error)
	DeleteImage(context.Context, identity.Principal, string, string) error
	Publish(context.Context, identity.Principal, string) (catalog.Product, error)
	Archive(context.Context, identity.Principal, string) (catalog.Product, error)
	AdjustInventory(context.Context, identity.Principal, string, int, string) (catalog.Variant, error)
	ListForAdmin(context.Context, identity.Principal) ([]catalog.Product, error)
	UpdateStatus(context.Context, identity.Principal, string, string, string) (catalog.Product, error)
	ListPublic(context.Context, catalog.Filters) (catalog.Page, error)
	FindPublic(context.Context, string) (catalog.Product, error)
}

type PurchaseService interface {
	Cart(context.Context, identity.Principal) (purchase.Cart, error)
	SetCartItem(context.Context, identity.Principal, string, int) (purchase.Cart, error)
	RemoveCartItem(context.Context, identity.Principal, string) (purchase.Cart, error)
	Checkout(context.Context, identity.Principal, string) (purchase.Purchase, error)
	ListPurchases(context.Context, identity.Principal) ([]purchase.Purchase, error)
	Purchase(context.Context, identity.Principal, string) (purchase.Purchase, error)
	SellerOrders(context.Context, identity.Principal) ([]purchase.SellerOrder, error)
	ConfirmPayment(context.Context, identity.Principal, string, string) (purchase.Purchase, error)
	HandleWebhook(context.Context, []byte, string) error
	Notifications(context.Context, identity.Principal) ([]purchase.Notification, error)
	UpdateSellerOrder(context.Context, identity.Principal, string, string, string) (purchase.SellerOrder, error)
	CancelPurchase(context.Context, identity.Principal, string, string) (purchase.Purchase, error)
	CreateReview(context.Context, identity.Principal, purchase.ReviewInput) (purchase.Review, error)
	Reviews(context.Context, string) (purchase.ReviewSummary, error)
	AdminOverview(context.Context, identity.Principal) (purchase.AdminOverview, error)
	AuditEvents(context.Context, identity.Principal) ([]purchase.AuditEvent, error)
}
