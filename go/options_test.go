package opensmtp

import (
	"testing"
	"time"
)

func TestOptionEnvMapping(t *testing.T) {
	cfg := defaultConfig()
	opts := []Option{
		WithStrategy("auto"),
		WithRelay("smtp.example.com", "user", "pass"),
		WithRelayPort(465),
		WithRelayTLS("tls"),
		WithDKIM("/keys/dkim.pem", "example.com", "s1"),
		WithConcurrency(16),
		WithHost("0.0.0.0"),
		WithPort(9000),
		WithAuthToken("secret"),
		WithTLSPolicy("required"),
		WithHELOHost("mail.example.com"),
		WithMaxRetries(5),
		WithRetryBackoff(2 * time.Minute),
		WithTimeout(45 * time.Second),
		WithRateLimit(500 * time.Millisecond),
		WithAdaptiveRateLimiting(false),
		WithQueueMode("memory"),
		WithQueueDir("/var/spool"),
		WithMaxMessageSize(1000000),
		WithWebhook("https://hooks.example.com", "whsecret"),
		WithConfigFile("/etc/opensmtp.json"),
		WithLogLevel("debug"),
		WithLogFormat("text"),
		WithShutdownTimeout(20 * time.Second),
		WithEnv("OPENSMTP_CUSTOM", "yes"),
	}
	for _, o := range opts {
		o(&cfg)
	}

	want := map[string]string{
		"OPENSMTP_STRATEGY":            "auto",
		"OPENSMTP_RELAY_HOST":          "smtp.example.com",
		"OPENSMTP_RELAY_USERNAME":      "user",
		"OPENSMTP_RELAY_PASSWORD":      "pass",
		"OPENSMTP_RELAY_PORT":          "465",
		"OPENSMTP_RELAY_TLS":           "tls",
		"OPENSMTP_DKIM_PRIVATE_KEY":    "/keys/dkim.pem",
		"OPENSMTP_DKIM_DOMAIN":         "example.com",
		"OPENSMTP_DKIM_SELECTOR":       "s1",
		"OPENSMTP_CONCURRENCY":         "16",
		"OPENSMTP_HOST":                "0.0.0.0",
		"OPENSMTP_PORT":                "9000",
		"OPENSMTP_AUTH_TOKEN":          "secret",
		"OPENSMTP_TLS_POLICY":          "required",
		"OPENSMTP_HELO_HOST":           "mail.example.com",
		"OPENSMTP_MAX_RETRIES":         "5",
		"OPENSMTP_RETRY_BACKOFF_MS":    "120000",
		"OPENSMTP_TIMEOUT_MS":          "45000",
		"OPENSMTP_RATE_LIMIT_MS":       "500",
		"OPENSMTP_RATE_ADAPTIVE":       "false",
		"OPENSMTP_QUEUE_MODE":          "memory",
		"OPENSMTP_QUEUE_DIR":           "/var/spool",
		"OPENSMTP_MAX_MESSAGE_SIZE":    "1000000",
		"OPENSMTP_WEBHOOK_URL":         "https://hooks.example.com",
		"OPENSMTP_WEBHOOK_SECRET":      "whsecret",
		"OPENSMTP_CONFIG":              "/etc/opensmtp.json",
		"OPENSMTP_LOG_LEVEL":           "debug",
		"OPENSMTP_LOG_FORMAT":          "text",
		"OPENSMTP_SHUTDOWN_TIMEOUT_MS": "20000",
		"OPENSMTP_CUSTOM":              "yes",
	}
	for k, v := range want {
		if cfg.env[k] != v {
			t.Errorf("env[%s] = %q, want %q", k, cfg.env[k], v)
		}
	}
	if cfg.shutdownTimeout != 20*time.Second {
		t.Errorf("shutdownTimeout = %v, want 20s", cfg.shutdownTimeout)
	}
}

func TestDKIMKeyPEMOption(t *testing.T) {
	cfg := defaultConfig()
	WithDKIMKeyPEM("-----BEGIN-----", "example.com", "sel")(&cfg)
	if cfg.env["OPENSMTP_DKIM_PRIVATE_KEY_PEM"] != "-----BEGIN-----" {
		t.Error("inline PEM not mapped")
	}
	if cfg.env["OPENSMTP_DKIM_DOMAIN"] != "example.com" || cfg.env["OPENSMTP_DKIM_SELECTOR"] != "sel" {
		t.Error("PEM domain/selector not mapped")
	}
}
