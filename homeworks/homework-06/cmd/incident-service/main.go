package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"

	incidentv1 "homework06/gen/incident/v1"
	"homework06/internal/audit"
	"homework06/internal/incident"
	"homework06/internal/interceptor"
	"homework06/internal/kafka"
	"homework06/internal/observability"
	"homework06/internal/outbox"
	"homework06/internal/postgres"
	grpcapi "homework06/internal/transport/grpc"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("incident-service stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	grpcAddr := flag.String("grpc-addr", "localhost:50051", "gRPC listen address")
	metricsAddr := flag.String("metrics-addr", "localhost:9091", "metrics listen address")
	databaseURL := flag.String("database-url", envOr("DATABASE_URL", "postgres://hw06:hw06@localhost:5432/hw06?sslmode=disable"), "PostgreSQL connection URL")
	kafkaBrokers := flag.String("kafka-brokers", envOr("KAFKA_BROKERS", "localhost:9092"), "comma-separated Kafka brokers")
	kafkaTopic := flag.String("kafka-topic", "incident.resolved", "Kafka topic")
	kafkaGroup := flag.String("kafka-group", "incident-audit", "Kafka consumer group")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := sql.Open("pgx", *databaseURL)
	if err != nil {
		return fmt.Errorf("open postgres: %w", err)
	}
	defer db.Close()

	migrationCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	err = postgres.MigrateSchema(migrationCtx, db)
	cancel()
	if err != nil {
		return err
	}

	var brokers []string
	for address := range strings.SplitSeq(*kafkaBrokers, ",") {
		if address = strings.TrimSpace(address); address != "" {
			brokers = append(brokers, address)
		}
	}
	if len(brokers) == 0 {
		return errors.New("kafka-brokers must contain at least one address")
	}

	publisher, err := kafka.NewPublisher(brokers, *kafkaTopic)
	if err != nil {
		return err
	}
	closePublisher := sync.OnceFunc(publisher.Close)
	defer closePublisher()

	consumer, err := kafka.NewConsumer(brokers, *kafkaTopic, *kafkaGroup, audit.NewConsumer(postgres.NewAuditStore(db)))
	if err != nil {
		return err
	}
	defer consumer.Close()

	grpcListener, err := net.Listen("tcp", *grpcAddr)
	if err != nil {
		return fmt.Errorf("listen for grpc: %w", err)
	}
	defer grpcListener.Close()

	metricsListener, err := net.Listen("tcp", *metricsAddr)
	if err != nil {
		return fmt.Errorf("listen for metrics: %w", err)
	}
	defer metricsListener.Close()

	metrics := observability.NewMetrics()
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", metrics.Handler())
	metricsServer := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	service := incident.NewService(postgres.NewIncidentStore(db))
	grpcServer := grpc.NewServer(grpc.ChainUnaryInterceptor(interceptor.AccessLog(logger), metrics.UnaryServer()))
	incidentv1.RegisterIncidentServiceServer(grpcServer, grpcapi.NewServer(service, logger))
	dispatcher := outbox.NewDispatcher(postgres.NewOutbox(db), publisher, logger)

	logger.Info("incident-service started", "grpc_address", grpcListener.Addr().String(), "metrics_address", metricsListener.Addr().String())

	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error {
		if err := grpcServer.Serve(grpcListener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return fmt.Errorf("serve grpc: %w", err)
		}
		return nil
	})
	group.Go(func() error {
		if err := metricsServer.Serve(metricsListener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve metrics: %w", err)
		}
		return nil
	})
	group.Go(func() error {
		dispatcher.Run(ctx)
		return nil
	})
	group.Go(func() error {
		consumer.Run(ctx, logger)
		return nil
	})
	group.Go(func() error {
		<-ctx.Done()
		closePublisher()
		return nil
	})
	group.Go(func() error {
		<-ctx.Done()
		shutdownGRPC(grpcServer)
		return nil
	})
	group.Go(func() error {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := metricsServer.Shutdown(shutdownCtx); err != nil {
			return errors.Join(err, metricsServer.Close())
		}
		return nil
	})

	return group.Wait()
}

func shutdownGRPC(server *grpc.Server) {
	done := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(done)
	}()

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		server.Stop()
		<-done
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
