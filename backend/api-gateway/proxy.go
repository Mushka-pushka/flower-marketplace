package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"gateway/internal/clientip"
	"gateway/internal/tracing"
)

// clientSuppliedHeaders are set only by trusted services; a client must never be able to send them.
var clientSuppliedHeaders = []string{"X-User-ID", "X-User-Role", "X-Internal-Token"}

var upstreamTransport = &http.Transport{
	DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	MaxIdleConnsPerHost:   32,
	IdleConnTimeout:       90 * time.Second,
	ResponseHeaderTimeout: 120 * time.Second,
}

// newProxy forwards requests to the upstream unchanged, including the Authorization header
// that every service verifies itself.
func newProxy(target *url.URL, ips *clientip.Resolver) http.Handler {
	return &httputil.ReverseProxy{
		Transport: tracing.Transport(upstreamTransport),
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
			// Overwrite X-Forwarded-For with the real client address resolved by trusted proxies.
			// pr.SetXForwarded() sets the direct peer, which is Envoy/gateway in production.
			if addr, ok := ips.Addr(pr.In); ok {
				pr.Out.Header.Set("X-Forwarded-For", addr.String())
			}
			for _, header := range clientSuppliedHeaders {
				pr.Out.Header.Del(header)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, context.Canceled) {
				return // the client went away
			}
			slog.Error("upstream request failed", "method", r.Method, "path", r.URL.Path, "upstream", target.Host, "error", err)
			writeError(w, http.StatusBadGateway, "service is temporarily unavailable")
		},
	}
}

// mount routes a path prefix (exactly and as a subtree) to a proxy.
func mount(mux *http.ServeMux, proxy http.Handler, prefixes ...string) {
	for _, prefix := range prefixes {
		mux.Handle(prefix, proxy)
		mux.Handle(prefix+"/", proxy)
	}
}

func newRouter(cfg *config) *http.ServeMux {
	auth := newProxy(cfg.auth, cfg.ips)
	catalog := newProxy(cfg.catalog, cfg.ips)
	order := newProxy(cfg.order, cfg.ips)
	payment := newProxy(cfg.payment, cfg.ips)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mount(mux, auth,
		"/api/v1/auth",
		"/api/v1/admin/sellers", "/api/v1/admin/users", "/api/v1/admin/stats", "/api/v1/admin/shop")
	mount(mux, catalog,
		"/api/v1/catalog", "/api/v1/seller",
		"/api/v1/admin/categories", "/api/v1/admin/reviews")
	mount(mux, order, "/api/v1/orders", "/api/v1/analytics", "/api/v1/notifications")
	mount(mux, payment, "/api/v1/payments")

	// Public static files: forwarded unchanged, GET only.
	mux.Handle("GET /uploads/avatars/", auth)
	mux.Handle("GET /uploads/products/", catalog)

	// Everything else, including /api/v1/internal/*, is not exposed.
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	return mux
}
