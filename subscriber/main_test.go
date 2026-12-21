package main

import "testing"

func TestLoadSettings(t *testing.T) {
	env := map[string]string{
		"QUEUE_NAME":         "bench-queue",
		"QUEUE_ACCESS_TYPE":  "non-exclusive",
		"SOLACE_TRUST_STORE": "/etc/solace/trust",
	}
	cfg, err := loadSettings(func(key string) string { return env[key] })
	if err != nil {
		t.Fatalf("loadSettings() error = %v", err)
	}
	if cfg.queue != "bench-queue" || cfg.queueAccess != "non-exclusive" {
		t.Fatalf("unexpected settings: %+v", cfg)
	}
	if cfg.reportInterval <= 0 {
		t.Fatalf("report interval = %s, want positive", cfg.reportInterval)
	}
	if cfg.broker.TrustStorePath != "/etc/solace/trust" {
		t.Fatalf("trust store path = %q", cfg.broker.TrustStorePath)
	}
}

func TestLoadSettingsDefaultsToExclusiveDurableQueue(t *testing.T) {
	cfg, err := loadSettings(func(string) string { return "" })
	if err != nil {
		t.Fatalf("loadSettings() error = %v", err)
	}
	queue := queueResource(cfg)
	if !queue.IsDurable() || !queue.IsExclusivelyAccessible() {
		t.Fatalf("default queue properties: durable=%t exclusive=%t, want both true",
			queue.IsDurable(), queue.IsExclusivelyAccessible())
	}
}

func TestQueueResourceSupportsNonExclusiveDurableQueues(t *testing.T) {
	queue := queueResource(settings{queue: "bench-queue", queueAccess: "non-exclusive"})
	if !queue.IsDurable() || queue.IsExclusivelyAccessible() {
		t.Fatalf("non-exclusive queue properties: durable=%t exclusive=%t, want durable and shared",
			queue.IsDurable(), queue.IsExclusivelyAccessible())
	}
}

func TestLoadSettingsRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
	}{
		{name: "empty queue", env: map[string]string{"QUEUE_NAME": " "}},
		{name: "invalid queue access", env: map[string]string{"QUEUE_ACCESS_TYPE": "shared"}},
		{name: "invalid report interval", env: map[string]string{"REPORT_INTERVAL": "0s"}},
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
