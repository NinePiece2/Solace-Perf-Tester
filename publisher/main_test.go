package main

import (
	"errors"
	"testing"
)

func TestPublishReceiptStats(t *testing.T) {
	stats := &publishReceiptStats{}
	stats.record(true, nil)
	stats.record(false, errors.New("no matching subscription"))

	if got := stats.received.Load(); got != 2 {
		t.Fatalf("receipt count = %d, want 2", got)
	}
	if got := stats.persisted.Load(); got != 1 {
		t.Fatalf("persisted count = %d, want 1", got)
	}
	if got := stats.failed.Load(); got != 1 {
		t.Fatalf("failure count = %d, want 1", got)
	}
	if failure := stats.firstFailure.Load(); failure == nil || failure.err.Error() != "no matching subscription" {
		t.Fatalf("first receipt failure = %v, want no matching subscription", failure)
	}
}

func TestPublishReceiptStatsReportsNonPersistenceWithoutError(t *testing.T) {
	stats := &publishReceiptStats{}
	stats.record(false, nil)

	if failure := stats.firstFailure.Load(); failure == nil {
		t.Fatal("expected a failure for an unpersisted receipt")
	}
}

func TestLoadSettings(t *testing.T) {
	env := map[string]string{
		"TOPIC":              "bench/load",
		"MESSAGE_SIZE":       "512",
		"MESSAGE_COUNT":      "25",
		"SOLACE_TRUST_STORE": "/etc/solace/trust",
	}
	cfg, err := loadSettings(func(key string) string { return env[key] })
	if err != nil {
		t.Fatalf("loadSettings() error = %v", err)
	}
	if cfg.topic != "bench/load" || cfg.messageSize != 512 || cfg.messageCount != 25 {
		t.Fatalf("unexpected settings: %+v", cfg)
	}
	if cfg.broker.Host != "tcp://localhost:55555" {
		t.Fatalf("default broker host = %q", cfg.broker.Host)
	}
	if cfg.broker.TrustStorePath != "/etc/solace/trust" {
		t.Fatalf("trust store path = %q", cfg.broker.TrustStorePath)
	}
}

func TestLoadSettingsRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
	}{
		{name: "zero payload", env: map[string]string{"MESSAGE_SIZE": "0"}},
		{name: "invalid count", env: map[string]string{"MESSAGE_COUNT": "many"}},
		{name: "negative duration", env: map[string]string{"DURATION": "-1s"}},
		{name: "empty topic", env: map[string]string{"TOPIC": " "}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadSettings(func(key string) string { return tt.env[key] })
			if err == nil {
				t.Fatal("loadSettings() expected an error")
			}
		})
	}
}

func TestRandomPayloadHasRequestedSize(t *testing.T) {
	payload, err := randomPayload(128)
	if err != nil {
		t.Fatalf("randomPayload() error = %v", err)
	}
	if len(payload) != 128 {
		t.Fatalf("payload size = %d, want 128", len(payload))
	}
}

func TestRandomPayloadRejectsNonPositiveSize(t *testing.T) {
	for _, size := range []int{0, -1} {
		if _, err := randomPayload(size); err == nil {
			t.Errorf("randomPayload(%d) expected an error", size)
		}
	}
}
