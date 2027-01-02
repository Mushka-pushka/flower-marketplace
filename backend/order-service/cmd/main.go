// @title           Flower Marketplace Order Service API
// @version         1.0
// @description     Заказы, статусы, отмена и аналитика продавца.
// @host            localhost:8083
// @BasePath        /api/v1
// @securityDefinitions.apikey Bearer
// @in              header
// @name            Authorization
// @description     Введите: Bearer <access-token>

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	httpSwagger "github.com/swaggo/http-swagger"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/client"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/config"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/handlers"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/middleware"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/worker"

	_ "github.com/Mushka-pushka/flower-marketplace/backend/order-service/docs"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/tracing"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("order service stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	envFile := os.Getenv("ENV_FILE")
	if envFile == "" {
		envFile = ".env"
	}
	if err := godotenv.Load(envFile); err != nil {
		slog.Info("no env file loaded, using the process environment", "file", envFile)
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := tracing.Setup(ctx, "order-service")
	if err != nil {
		return fmt.Errorf("set up tracing: %w", err)
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTracing(flushCtx)
	}()

	dbCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL())
	if err != nil {
		return fmt.Errorf("parse database url: %w", err)
	}
	db, err := pgxpool.NewWithConfig(ctx, tracing.Pgx(dbCfg))
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.Close()
	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	defer cancelPing()
	if err := db.Ping(pingCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	orderRepo := repository.NewOrderRepository(db)
	analyticsRepo := repository.NewAnalyticsRepository(db)
	outboxRepo := repository.NewOutboxRepository(db)
	notificationRepo := repository.NewNotificationRepository(db)

	catalog := client.NewCatalogClient(cfg.CatalogInternalURL, cfg.InternalAPIToken)

	// Создаем издателя (он ленивый, подключится при первой отправке).
	publisher := messaging.NewPublisher(cfg.RabbitMQURL)
	defer publisher.Close()

	orderService := service.NewOrderService(orderRepo, catalog, outboxRepo, cfg.PlatformCommission).
		WithNotifications(notificationRepo)
	analyticsService := service.NewAnalyticsService(analyticsRepo, orderRepo)
	notificationService := service.NewNotificationService().WithSMTP(service.SMTPSettings{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		User:     cfg.SMTPUser,
		Password: cfg.SMTPPassword,
		From:     cfg.SMTPFrom,
	})
	inboxService := service.NewInboxService(notificationRepo)

	orderHandler := handlers.NewOrderHandler(orderService)
	analyticsHandler := handlers.NewAnalyticsHandler(analyticsService)
	notificationHandler := handlers.NewNotificationHandler(inboxService)
	healthHandler := handlers.NewHealthHandler(db)

	auth := middleware.NewAuthenticator(cfg.JWTSecret, cfg.InternalAPIToken)
	authenticated := auth.Required
	seller := func(h http.HandlerFunc) http.HandlerFunc { return auth.RequireRole(h, middleware.RoleSeller) }
	admin := func(h http.HandlerFunc) http.HandlerFunc { return auth.RequireRole(h, middleware.RoleAdmin) }

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler.Health)
	mux.HandleFunc("GET /readyz", healthHandler.Health)
	mux.HandleFunc("GET /livez", healthHandler.Live)

	mux.HandleFunc("POST /api/v1/orders", authenticated(orderHandler.CreateOrder))
	mux.HandleFunc("GET /api/v1/orders", authenticated(orderHandler.ListMyOrders))
	mux.HandleFunc("GET /api/v1/orders/items", authenticated(orderHandler.ListMyOrderItems))
	mux.HandleFunc("GET /api/v1/orders/can-review", authenticated(orderHandler.CanReview))
	mux.HandleFunc("GET /api/v1/orders/shop", seller(orderHandler.ListShopOrders))
	mux.HandleFunc("GET /api/v1/orders/{id}", authenticated(orderHandler.GetOrder))
	mux.HandleFunc("GET /api/v1/internal/orders/{id}", auth.InternalOnly(orderHandler.InternalGetOrder))
	mux.HandleFunc("POST /api/v1/orders/{id}/cancel", authenticated(orderHandler.CancelOrder))
	mux.HandleFunc("PUT /api/v1/orders/{id}/status", seller(orderHandler.UpdateOrderStatus))

	mux.HandleFunc("GET /api/v1/notifications", authenticated(notificationHandler.List))
	mux.HandleFunc("GET /api/v1/notifications/unread-count", authenticated(notificationHandler.UnreadCount))
	mux.HandleFunc("POST /api/v1/notifications/{id}/read", authenticated(notificationHandler.MarkRead))
	mux.HandleFunc("POST /api/v1/notifications/read-all", authenticated(notificationHandler.MarkAllRead))

	mux.HandleFunc("GET /api/v1/analytics/seller", seller(analyticsHandler.Summary))
	mux.HandleFunc("GET /api/v1/analytics/popular", seller(analyticsHandler.Popular))
	mux.HandleFunc("GET /api/v1/analytics/statuses", seller(analyticsHandler.Statuses))
	mux.HandleFunc("GET /api/v1/analytics/dynamics", seller(analyticsHandler.Dynamics))

	if cfg.SereneDBURL != "" {
		serenedb, err := repository.NewSereneDBPool(ctx, cfg.SereneDBURL)
		if err != nil {
			return fmt.Errorf("connect to serenedb: %w", err)
		}
		defer serenedb.Close()
		olapHandler := handlers.NewOLAPAnalyticsHandler(
			service.NewOLAPAnalyticsService(repository.NewOLAPAnalyticsRepository(serenedb), orderRepo))
		mux.HandleFunc("GET /api/v1/analytics/seller/trend", seller(olapHandler.Trend))
		mux.HandleFunc("GET /api/v1/analytics/seller/status-days", seller(olapHandler.StatusDays))
		mux.HandleFunc("GET /api/v1/analytics/admin/sales-by-city", admin(olapHandler.SalesByCity))
	}

	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           tracing.Handler(middleware.Recover(middleware.Logging(mux)), "order-service"),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	var wg sync.WaitGroup
	workerErr := make(chan error, 4)
	startWorker := func(name string, run func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := run(ctx); err != nil {
				workerErr <- fmt.Errorf("%s: %w", name, err)
			}
		}()
	}

	// Запускаем воркеры (они переподключаются сами)
	startWorker("payment worker", worker.NewPaymentWorker(orderService, cfg.RabbitMQURL).Run)
	startWorker("notification worker", worker.NewNotificationWorker(notificationService, cfg.RabbitMQURL).
		WithDeadLetters(publisher).Run)
	startWorker("unpaid order sweeper", func(ctx context.Context) error {
		return worker.RunUnpaidOrderSweeper(ctx, orderService, cfg.UnpaidOrderTTL, time.Minute)
	})
	startWorker("outbox relay", worker.NewOutboxRelay(outboxRepo, publisher).Run)

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("order service listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	var runErr error
	select {
	case <-ctx.Done():
		slog.Info("shutting down")
	case runErr = <-serverErr:
	case runErr = <-workerErr:
	}

	stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		runErr = errors.Join(runErr, fmt.Errorf("shutdown server: %w", err))
	}
	wg.Wait()
	return runErr
}
