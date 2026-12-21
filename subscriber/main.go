package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"solace-perf-tester/internal/broker"
	"solace.dev/go/messaging/pkg/solace"
	"solace.dev/go/messaging/pkg/solace/config"
	"solace.dev/go/messaging/pkg/solace/resource"
)

type settings struct {
	broker         broker.Config
	queue          string
	queueAccess    string
	reportInterval time.Duration
}

func loadSettings(getenv func(string) string) (settings, error) {
	cfg := settings{
		broker:         broker.ConfigFromEnv(getenv),
		queue:          envOrDefault(getenv, "QUEUE_NAME", "perf-test-queue"),
		queueAccess:    envOrDefault(getenv, "QUEUE_ACCESS_TYPE", "exclusive"),
		reportInterval: time.Second,
	}
	if value := getenv("REPORT_INTERVAL"); value != "" {
		interval, err := time.ParseDuration(value)
		if err != nil || interval <= 0 {
			return settings{}, fmt.Errorf("REPORT_INTERVAL must be a positive duration")
		}
		cfg.reportInterval = interval
	}
	if strings.TrimSpace(cfg.queue) == "" {
		return settings{}, fmt.Errorf("QUEUE_NAME must not be empty")
	}
	if cfg.queueAccess != "exclusive" && cfg.queueAccess != "non-exclusive" {
		return settings{}, fmt.Errorf("QUEUE_ACCESS_TYPE must be exclusive or non-exclusive")
	}
	return cfg, nil
}

func envOrDefault(getenv func(string) string, key, fallback string) string {
	if value := getenv(key); value != "" {
		return value
	}
	return fallback
}

func queueResource(cfg settings) *resource.Queue {
	if cfg.queueAccess == "non-exclusive" {
		return resource.QueueDurableNonExclusive(cfg.queue)
	}
	return resource.QueueDurableExclusive(cfg.queue)
}

func run(ctx context.Context, cfg settings, output io.Writer) (retErr error) {
	service, err := broker.NewMessagingService(cfg.broker)
	if err != nil {
		return fmt.Errorf("connect to Solace broker: %w", err)
	}
	defer func() {
		if err := service.Disconnect(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("disconnect from Solace broker: %w", err))
		}
	}()

	receiver, err := service.CreatePersistentMessageReceiverBuilder().
		WithMissingResourcesCreationStrategy(config.PersistentReceiverDoNotCreateMissingResources).
		WithMessageAutoAcknowledgement().
		Build(queueResource(cfg))
	if err != nil {
		return fmt.Errorf("create persistent receiver: %w", err)
	}
	if err := receiver.Start(); err != nil {
		return fmt.Errorf("start persistent receiver: %w", err)
	}
	defer func() {
		if err := receiver.Terminate(5 * time.Second); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("terminate persistent receiver: %w", err))
		}
	}()

	if _, err := fmt.Fprintf(output, "receiving queue=%q\n", cfg.queue); err != nil {
		return fmt.Errorf("write subscriber status: %w", err)
	}
	started := time.Now()
	lastReport := started
	lastCount := uint64(0)
	received := uint64(0)
	ticker := time.NewTicker(cfg.reportInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			goto finished
		case now := <-ticker.C:
			receivedInInterval := received - lastCount
			elapsed := now.Sub(lastReport).Seconds()
			if _, err := fmt.Fprintf(output, "received=%d interval_tps=%.2f total_tps=%.2f\n",
				received, float64(receivedInInterval)/elapsed, float64(received)/now.Sub(started).Seconds()); err != nil {
				return fmt.Errorf("write subscriber statistics: %w", err)
			}
			lastReport = now
			lastCount = received
		default:
		}

		inbound, err := receiver.ReceiveMessage(250 * time.Millisecond)
		if err != nil {
			var timeoutErr *solace.TimeoutError
			if errors.As(err, &timeoutErr) {
				continue
			}
			return fmt.Errorf("receive message: %w", err)
		}
		received++
		inbound.Dispose()
	}

finished:
	elapsed := time.Since(started).Seconds()
	if _, err := fmt.Fprintf(output, "finished received=%d average_tps=%.2f elapsed_seconds=%.2f\n",
		received, float64(received)/elapsed, elapsed); err != nil {
		return fmt.Errorf("write subscriber summary: %w", err)
	}
	return nil
}

func main() {
	cfg, err := loadSettings(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg, os.Stdout); err != nil {
		log.Fatal(err)
	}
}
