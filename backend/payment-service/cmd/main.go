// @title           Flower Marketplace Payment Service API
// @version         1.0
// @description     Платежи по заказам через фейковый платёжный шлюз (песочница): оплата картой, наличными при получении, возвраты.
// @host            localhost:8084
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

	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/client"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/config"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/handlers"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/middleware"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/provider"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/repository"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/service"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/worker"

	_ "github.com/Mushka-pushka/flower-marketplace/backend/payment-service/docs"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/tracing"
)

const maintenanceInterval = 30 * time.Second

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("payment service stopped", "error", err)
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

	shutdownTracing, err := tracing.Setup(ctx, "payment-service")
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

	// Создаем издателя (ленивый, подключается при первой отправке).
	publisher := messaging.NewPublisher(cfg.RabbitMQURL)
	defer publisher.Close()

	paymentRepo := repository.NewPaymentRepository(db)
	orders := client.NewOrderClient(cfg.OrderInternalURL, cfg.InternalAPIToken)
	gateway := provider.NewSandbox(cfg.SuccessRate, cfg.SandboxLatency)
	paymentService := service.NewPaymentService(paymentRepo, orders, gateway, publisher, cfg.PaymentTTL)

	paymentHandler := handlers.NewPaymentHandler(paymentService)
	healthHandler := handlers.NewHealthHandler(db)

	auth := middleware.NewAuthenticator(cfg.JWTSecret, cfg.InternalAPIToken)
	authenticated := auth.Required

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler.Health)
	mux.HandleFunc("GET /readyz", healthHandler.Health)
	mux.HandleFunc("GET /livez", healthHandler.Live)
	mux.HandleFunc("POST /api/v1/payments", authenticated(paymentHandler.CreatePayment))
	mux.HandleFunc("POST /api/v1/payments/{id}/pay", authenticated(paymentHandler.Pay))
	mux.HandleFunc("GET /api/v1/payments/order/{orderId}", authenticated(paymentHandler.GetPaymentByOrder))
	mux.HandleFunc("GET /api/v1/payments/{id}", authenticated(paymentHandler.GetPayment))
	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           tracing.Handler(middleware.Recover(middleware.Logging(mux)), "payment-service"),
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
	startWorker("order.created consumer", func(ctx context.Context) error {
		return worker.ConsumeOrderCreated(ctx, cfg.RabbitMQURL, paymentService)
	})
	startWorker("order.cancelled consumer", func(ctx context.Context) error {
		return worker.ConsumeOrderCancelled(ctx, cfg.RabbitMQURL, paymentService)
	})
	startWorker("maintenance", func(ctx context.Context) error {
		return worker.RunMaintenance(ctx, paymentService, maintenanceInterval)
	})

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("payment service listening", "addr", srv.Addr)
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
