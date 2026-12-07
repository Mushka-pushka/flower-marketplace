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
	amqp "github.com/rabbitmq/amqp091-go"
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
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("order service stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load("../../.env"); err != nil {
		slog.Info("no .env file loaded, using the process environment")
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := pgxpool.New(ctx, cfg.DatabaseURL())
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.Close()
	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	defer cancelPing()
	if err := db.Ping(pingCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	conn, err := amqp.Dial(cfg.RabbitMQURL)
	if err != nil {
		return fmt.Errorf("connect to RabbitMQ: %w", err)
	}
	defer conn.Close()

	publishCh, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open publisher channel: %w", err)
	}
	defer publishCh.Close()
	paymentCh, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open payment channel: %w", err)
	}
	defer paymentCh.Close()
	notifyCh, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open notification channel: %w", err)
	}
	defer notifyCh.Close()

	if err := messaging.DeclareQueues(publishCh); err != nil {
		return err
	}

	orderRepo := repository.NewOrderRepository(db)
	analyticsRepo := repository.NewAnalyticsRepository(db)

	catalog := client.NewCatalogClient(cfg.CatalogInternalURL, cfg.InternalAPIToken)
	publisher := messaging.NewPublisher(publishCh)

	orderService := service.NewOrderService(orderRepo, catalog, publisher, cfg.PlatformCommission)
	analyticsService := service.NewAnalyticsService(analyticsRepo, orderRepo)
	notificationService := service.NewNotificationService()

	orderHandler := handlers.NewOrderHandler(orderService)
	analyticsHandler := handlers.NewAnalyticsHandler(analyticsService)
	healthHandler := handlers.NewHealthHandler(db)

	auth := middleware.NewAuthenticator(cfg.JWTSecret, cfg.InternalAPIToken)
	authenticated := auth.Required
	seller := func(h http.HandlerFunc) http.HandlerFunc { return auth.RequireRole(h, middleware.RoleSeller) }

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler.Health)

	mux.HandleFunc("POST /api/v1/orders", authenticated(orderHandler.CreateOrder))
	mux.HandleFunc("GET /api/v1/orders", authenticated(orderHandler.ListMyOrders))
	mux.HandleFunc("GET /api/v1/orders/items", authenticated(orderHandler.ListMyOrderItems))
	mux.HandleFunc("GET /api/v1/orders/can-review", authenticated(orderHandler.CanReview))
	mux.HandleFunc("GET /api/v1/orders/shop", seller(orderHandler.ListShopOrders))
	mux.HandleFunc("GET /api/v1/orders/{id}", authenticated(orderHandler.GetOrder))
	mux.HandleFunc("GET /api/v1/internal/orders/{id}", auth.InternalOnly(orderHandler.InternalGetOrder))
	mux.HandleFunc("POST /api/v1/orders/{id}/cancel", authenticated(orderHandler.CancelOrder))
	mux.HandleFunc("PUT /api/v1/orders/{id}/status", seller(orderHandler.UpdateOrderStatus))

	mux.HandleFunc("GET /api/v1/analytics/seller", seller(analyticsHandler.Summary))
	mux.HandleFunc("GET /api/v1/analytics/popular", seller(analyticsHandler.Popular))
	mux.HandleFunc("GET /api/v1/analytics/statuses", seller(analyticsHandler.Statuses))
	mux.HandleFunc("GET /api/v1/analytics/dynamics", seller(analyticsHandler.Dynamics))

	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           middleware.Recover(middleware.Logging(mux)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	var wg sync.WaitGroup
	workerErr := make(chan error, 3)
	startWorker := func(name string, run func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := run(ctx); err != nil {
				workerErr <- fmt.Errorf("%s: %w", name, err)
			}
		}()
	}
	startWorker("payment worker", worker.NewPaymentWorker(orderService, paymentCh).Run)
	startWorker("notification worker", worker.NewNotificationWorker(notificationService, notifyCh).Run)
	startWorker("unpaid order sweeper", func(ctx context.Context) error {
		return worker.RunUnpaidOrderSweeper(ctx, orderService, cfg.UnpaidOrderTTL, time.Minute)
	})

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

	stop() // stops the workers
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		runErr = errors.Join(runErr, fmt.Errorf("shutdown server: %w", err))
	}
	wg.Wait()
	return runErr
}
