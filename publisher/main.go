package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"solace-perf-tester/internal/broker"
	"solace.dev/go/messaging/pkg/solace"
	"solace.dev/go/messaging/pkg/solace/resource"
)

type receiptFailure struct {
	err error
}

type publishReceiptStats struct {
	received     atomic.Uint64
	persisted    atomic.Uint64
	failed       atomic.Uint64
	firstFailure atomic.Pointer[receiptFailure]
}

func (s *publishReceiptStats) record(persisted bool, receiptErr error) {
	s.received.Add(1)
	if persisted && receiptErr == nil {
		s.persisted.Add(1)
		return
	}

	s.failed.Add(1)
	if receiptErr == nil {
		receiptErr = errors.New("broker did not confirm message persistence")
	}
	s.firstFailure.CompareAndSwap(nil, &receiptFailure{err: receiptErr})
}

type settings struct {
	broker         broker.Config
	topic          string
	messageSize    int
	duration       time.Duration
	messageCount   uint64
	reportInterval time.Duration
}

func loadSettings(getenv func(string) string) (settings, error) {
	cfg := settings{
		broker:         broker.ConfigFromEnv(getenv),
		topic:          envOrDefault(getenv, "TOPIC", "perf/test"),
		messageSize:    1024,
		reportInterval: time.Second,
	}

	if value := getenv("MESSAGE_SIZE"); value != "" {
		size, err := strconv.Atoi(value)
		if err != nil || size < 1 {
			return settings{}, fmt.Errorf("MESSAGE_SIZE must be a positive integer")
		}
		cfg.messageSize = size
	}
	if value := getenv("DURATION"); value != "" {
		duration, err := time.ParseDuration(value)
		if err != nil || duration < 0 {
			return settings{}, fmt.Errorf("DURATION must be a non-negative duration")
		}
		cfg.duration = duration
	}
	if value := getenv("MESSAGE_COUNT"); value != "" {
		count, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return settings{}, fmt.Errorf("MESSAGE_COUNT must be a non-negative integer")
		}
		cfg.messageCount = count
	}
	if value := getenv("REPORT_INTERVAL"); value != "" {
		interval, err := time.ParseDuration(value)
		if err != nil || interval <= 0 {
			return settings{}, fmt.Errorf("REPORT_INTERVAL must be a positive duration")
		}
		cfg.reportInterval = interval
	}
	if strings.TrimSpace(cfg.topic) == "" {
		return settings{}, fmt.Errorf("TOPIC must not be empty")
	}
	return cfg, nil
}

func envOrDefault(getenv func(string) string, key, fallback string) string {
	if value := getenv(key); value != "" {
		return value
	}
	return fallback
}

func randomPayload(size int) ([]byte, error) {
	if size < 1 {
		return nil, fmt.Errorf("message size must be positive")
	}
	payload := make([]byte, size)
	if _, err := rand.Read(payload); err != nil {
		return nil, fmt.Errorf("generate random payload: %w", err)
	}
	return payload, nil
}

func run(ctx context.Context, cfg settings, output io.Writer) (retErr error) {
	payload, err := randomPayload(cfg.messageSize)
	if err != nil {
		return err
	}

	service, err := broker.NewMessagingService(cfg.broker)
	if err != nil {
		return fmt.Errorf("connect to Solace broker: %w", err)
	}
	defer func() {
		if err := service.Disconnect(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("disconnect from Solace broker: %w", err))
		}
	}()

	publisher, err := service.CreatePersistentMessagePublisherBuilder().
		OnBackPressureWait(1024).
		Build()
	if err != nil {
		return fmt.Errorf("create persistent publisher: %w", err)
	}
	receipts := &publishReceiptStats{}
	publisher.SetMessagePublishReceiptListener(func(receipt solace.PublishReceipt) {
		receipts.record(receipt.IsPersisted(), receipt.GetError())
	})
	if err := publisher.Start(); err != nil {
		return fmt.Errorf("start persistent publisher: %w", err)
	}
	publisherTerminated := false
	defer func() {
		if !publisherTerminated {
			if err := publisher.Terminate(30 * time.Second); err != nil {
				retErr = errors.Join(retErr, fmt.Errorf("terminate persistent publisher: %w", err))
			}
		}
	}()

	if _, err := fmt.Fprintf(output, "publishing topic=%q message_size_bytes=%d\n", cfg.topic, cfg.messageSize); err != nil {
		return fmt.Errorf("write publisher status: %w", err)
	}
	started := time.Now()
	lastReport := started
	lastCount := uint64(0)
	lastPersisted := uint64(0)
	published := uint64(0)
	ticker := time.NewTicker(cfg.reportInterval)
	defer ticker.Stop()
	destination := resource.TopicOf(cfg.topic)

	for cfg.messageCount == 0 || published < cfg.messageCount {
		select {
		case <-ctx.Done():
			goto finished
		case now := <-ticker.C:
			publishedInInterval := published - lastCount
			persisted := receipts.persisted.Load()
			persistedInInterval := persisted - lastPersisted
			elapsed := now.Sub(lastReport).Seconds()
			if _, err := fmt.Fprintf(output,
				"published=%d publish_tps=%.2f total_publish_tps=%.2f broker_persisted=%d persist_tps=%.2f receipt_failures=%d\n",
				published, float64(publishedInInterval)/elapsed, float64(published)/now.Sub(started).Seconds(),
				persisted, float64(persistedInInterval)/elapsed, receipts.failed.Load()); err != nil {
				return fmt.Errorf("write publisher statistics: %w", err)
			}
			lastReport = now
			lastCount = published
			lastPersisted = persisted
		default:
		}

		if failure := receipts.firstFailure.Load(); failure != nil {
			return fmt.Errorf("broker publish receipt failure: %w", failure.err)
		}
		if err := publisher.PublishBytes(payload, destination); err != nil {
			return fmt.Errorf("publish message %d: %w", published+1, err)
		}
		published++
	}

finished:
	terminateErr := publisher.Terminate(30 * time.Second)
	publisherTerminated = true
	elapsed := time.Since(started).Seconds()
	persisted := receipts.persisted.Load()
	if _, err := fmt.Fprintf(output,
		"finished published=%d average_publish_tps=%.2f broker_receipts=%d broker_persisted=%d receipt_failures=%d average_persist_tps=%.2f elapsed_seconds=%.2f\n",
		published, float64(published)/elapsed, receipts.received.Load(), persisted, receipts.failed.Load(),
		float64(persisted)/elapsed, elapsed); err != nil {
		return fmt.Errorf("write publisher summary: %w", err)
	}
	if terminateErr != nil {
		return fmt.Errorf("flush pending publishes: %w", terminateErr)
	}
	if failure := receipts.firstFailure.Load(); failure != nil {
		return fmt.Errorf("broker failed to persist %d of %d publish receipts: %w",
			receipts.failed.Load(), receipts.received.Load(), failure.err)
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
	if cfg.duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.duration)
		defer cancel()
	}
	if err := run(ctx, cfg, os.Stdout); err != nil {
		log.Fatal(err)
	}
}
