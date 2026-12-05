package httpapi

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/christolx/cartlabs/internal/domain"
	"github.com/christolx/cartlabs/internal/identity"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

func (a *api) auth(next func(http.ResponseWriter, *http.Request, identity.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.config.identity == nil {
			writeProblem(w, http.StatusServiceUnavailable, "application services unavailable")
			return
		}
		header := r.Header.Get("Authorization")
		kind, raw, ok := strings.Cut(header, " ")
		if !ok || !strings.EqualFold(kind, "Bearer") || strings.TrimSpace(raw) == "" {
			writeProblem(w, http.StatusUnauthorized, "bearer token required")
			return
		}
		principal, err := a.config.identity.Authenticate(r.Context(), strings.TrimSpace(raw))
		if err != nil {
			writeError(w, err)
			return
		}
		if err := a.checkMutationLimit(r, principal); err != nil {
			writeError(w, err)
			return
		}
		trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("enduser.id", principal.UserID), attribute.String("enduser.role", string(principal.Role)))
		next(w, r, principal)
	}
}

func (a *api) checkAuthLimit(r *http.Request, subject string) error {
	if a.config.rateLimiter == nil {
		return nil
	}
	host := a.clientIP(r)
	allowed, err := a.config.rateLimiter.Allow(r.Context(), identity.RateLimitKey(host, subject), 10, time.Minute)
	if err != nil {
		return domain.ErrUnavailable
	}
	if !allowed {
		return domain.ErrRateLimited
	}
	return nil
}

func (a *api) clientIP(r *http.Request) string {
	proxyToken := r.Header.Get("X-Cartlabs-Proxy-Token")
	if len(a.config.trustedProxyToken) > 0 && len(proxyToken) == len(a.config.trustedProxyToken) &&
		subtle.ConstantTimeCompare([]byte(proxyToken), []byte(a.config.trustedProxyToken)) == 1 {
		forwarded := strings.TrimSpace(r.Header.Get("X-Cartlabs-Client-IP"))
		if net.ParseIP(forwarded) != nil {
			return forwarded
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return host
}

func (a *api) checkMutationLimit(r *http.Request, principal identity.Principal) error {
	if a.config.rateLimiter == nil || r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return nil
	}
	allowed, err := a.config.rateLimiter.Allow(r.Context(), "mutation:"+principal.UserID, 120, time.Minute)
	if err != nil {
		return domain.ErrUnavailable
	}
	if !allowed {
		return domain.ErrRateLimited
	}
	return nil
}

func (a *api) setRefreshCookie(w http.ResponseWriter, value string) {
	http.SetCookie(w, &http.Cookie{Name: a.config.cookieName, Value: value, Path: a.config.cookiePath, MaxAge: a.config.refreshMaxAge,
		HttpOnly: true, Secure: a.config.cookieSecure, SameSite: http.SameSiteStrictMode})
}

func (a *api) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: a.config.cookieName, Path: a.config.cookiePath, MaxAge: -1,
		HttpOnly: true, Secure: a.config.cookieSecure, SameSite: http.SameSiteStrictMode})
}

func (a *api) refreshCookie(r *http.Request) string {
	cookie, err := r.Cookie(a.config.cookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}
