package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/christolx/cartlabs/internal/contract"
	"github.com/christolx/cartlabs/internal/observability"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

type Server struct {
	handler http.Handler
}

type serverConfig struct {
	identity          IdentityService
	stores            StoreService
	catalog           CatalogService
	purchases         PurchaseService
	cookieSecure      bool
	refreshMaxAge     int
	rateLimiter       RateLimiter
	cookieName        string
	cookiePath        string
	metrics           *observability.HTTPMetrics
	trustedProxyToken string
}

func WithAuthRateLimiter(limiter RateLimiter) Option {
	return func(config *serverConfig) { config.rateLimiter = limiter }
}

func WithTrustedClientIP(proxyToken string) Option {
	return func(config *serverConfig) { config.trustedProxyToken = proxyToken }
}

type Option func(*serverConfig)

func WithServices(identityService IdentityService, storeService StoreService, catalogService CatalogService) Option {
	return func(config *serverConfig) {
		config.identity = identityService
		config.stores = storeService
		config.catalog = catalogService
	}
}

func WithPurchaseService(service PurchaseService) Option {
	return func(config *serverConfig) { config.purchases = service }
}

func WithMetrics(metrics *observability.HTTPMetrics) Option {
	return func(config *serverConfig) { config.metrics = metrics }
}

func WithRefreshCookie(secure bool, maxAge time.Duration) Option {
	return func(config *serverConfig) {
		config.cookieSecure = secure
		config.refreshMaxAge = int(maxAge.Seconds())
		if secure {
			config.cookieName = "__Host-cartlabs_refresh"
			config.cookiePath = "/"
		}
	}
}

type api struct {
	checker ReadinessChecker
	config  serverConfig
}

func New(checker ReadinessChecker, logger *slog.Logger, options ...Option) *Server {
	config := serverConfig{refreshMaxAge: int((7 * 24 * time.Hour).Seconds()), cookieName: "cartlabs_refresh", cookiePath: "/api/v1/auth"}
	for _, option := range options {
		option(&config)
	}
	application := &api{checker: checker, config: config}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health/live", application.liveness)
	mux.HandleFunc("GET /api/v1/health/ready", application.readiness)
	mux.HandleFunc("POST /api/v1/auth/login", application.login)
	mux.HandleFunc("POST /api/v1/auth/demo-login", application.demoLogin)
	mux.HandleFunc("POST /api/v1/auth/refresh", application.refresh)
	mux.HandleFunc("POST /api/v1/auth/logout", application.logout)
	mux.HandleFunc("GET /api/v1/me", application.auth(application.currentUser))
	mux.HandleFunc("GET /api/v1/categories", application.categories)
	mux.HandleFunc("GET /api/v1/catalog/products", application.catalogProducts)
	mux.HandleFunc("GET /api/v1/catalog/products/{slug}", application.catalogProduct)
	mux.HandleFunc("GET /api/v1/catalog/stores/{slug}", application.catalogStore)
	mux.HandleFunc("GET /api/v1/seller/store", application.auth(application.getStore))
	mux.HandleFunc("POST /api/v1/seller/store", application.auth(application.createStore))
	mux.HandleFunc("PATCH /api/v1/seller/store", application.auth(application.updateStore))
	mux.HandleFunc("GET /api/v1/seller/products", application.auth(application.sellerProducts))
	mux.HandleFunc("POST /api/v1/seller/products", application.auth(application.createProduct))
	mux.HandleFunc("GET /api/v1/seller/products/{productId}", application.auth(application.sellerProduct))
	mux.HandleFunc("PATCH /api/v1/seller/products/{productId}", application.auth(application.updateProduct))
	mux.HandleFunc("POST /api/v1/seller/products/{productId}/variants", application.auth(application.createVariant))
	mux.HandleFunc("POST /api/v1/seller/products/{productId}/images", application.auth(application.createImage))
	mux.HandleFunc("PUT /api/v1/seller/products/{productId}/images/{imageId}", application.auth(application.replaceImage))
	mux.HandleFunc("DELETE /api/v1/seller/products/{productId}/images/{imageId}", application.auth(application.deleteImage))
	mux.HandleFunc("POST /api/v1/seller/products/{productId}/publish", application.auth(application.publishProduct))
	mux.HandleFunc("POST /api/v1/seller/products/{productId}/archive", application.auth(application.archiveProduct))
	mux.HandleFunc("PATCH /api/v1/seller/variants/{variantId}/inventory", application.auth(application.adjustInventory))
	mux.HandleFunc("GET /api/v1/admin/stores", application.auth(application.adminStores))
	mux.HandleFunc("GET /api/v1/admin/users", application.auth(application.adminUsers))
	mux.HandleFunc("PATCH /api/v1/admin/users/{userId}/status", application.auth(application.updateUserStatus))
	mux.HandleFunc("PATCH /api/v1/admin/stores/{storeId}/moderation", application.auth(application.moderateStore))
	mux.HandleFunc("GET /api/v1/admin/products", application.auth(application.adminProducts))
	mux.HandleFunc("PATCH /api/v1/admin/products/{productId}/status", application.auth(application.updateProductStatus))
	mux.HandleFunc("GET /api/v1/cart", application.auth(application.getCart))
	mux.HandleFunc("PUT /api/v1/cart/items/{variantId}", application.auth(application.setCartItem))
	mux.HandleFunc("DELETE /api/v1/cart/items/{variantId}", application.auth(application.removeCartItem))
	mux.HandleFunc("POST /api/v1/checkout", application.auth(application.checkout))
	mux.HandleFunc("GET /api/v1/purchases", application.auth(application.listPurchases))
	mux.HandleFunc("GET /api/v1/purchases/{purchaseId}", application.auth(application.getPurchase))
	mux.HandleFunc("POST /api/v1/purchases/{purchaseId}/pay", application.auth(application.confirmPayment))
	mux.HandleFunc("GET /api/v1/seller/orders", application.auth(application.sellerOrders))
	mux.HandleFunc("PATCH /api/v1/seller/orders/{orderId}/status", application.auth(application.updateSellerOrder))
	mux.HandleFunc("POST /api/v1/purchases/{purchaseId}/cancel", application.auth(application.cancelPurchase))
	mux.HandleFunc("POST /api/v1/reviews", application.auth(application.createReview))
	mux.HandleFunc("GET /api/v1/catalog/products/{slug}/reviews", application.productReviews)
	mux.HandleFunc("GET /api/v1/admin/overview", application.auth(application.adminOverview))
	mux.HandleFunc("GET /api/v1/admin/audit-events", application.auth(application.auditEvents))
	mux.HandleFunc("GET /api/v1/notifications", application.auth(application.notifications))
	mux.HandleFunc("POST /api/v1/payments/webhook", application.paymentWebhook)
	if config.metrics != nil {
		mux.Handle("GET /metrics", config.metrics.Handler())
	}

	validatedMux := validateOpenAPIRequests(newOpenAPIRouter(), mux)
	var handler http.Handler = recoverPanic(logger, routeSpan(mux, validatedMux))
	handler = securityHeaders(handler)
	handler = requestLogger(logger, handler)
	if config.metrics != nil {
		handler = config.metrics.Middleware("api", handler)
	}
	handler = requestID(handler)
	handler = otelhttp.NewHandler(handler, "http.server", otelhttp.WithSpanNameFormatter(func(_ string, request *http.Request) string { return request.Method }))
	return &Server{handler: handler}
}

func (s *Server) Handler() http.Handler { return s.handler }

func (a *api) liveness(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, contractHealth(contract.Ok, nil))
}

func (a *api) readiness(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	dependencies, ready := a.checker.Check(ctx)
	if !ready {
		writeJSON(w, http.StatusServiceUnavailable, contractHealth(contract.Degraded, dependencies))
		return
	}
	writeJSON(w, http.StatusOK, contractHealth(contract.Ok, dependencies))
}
