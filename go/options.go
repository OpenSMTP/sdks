package opensmtp

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

// Option configures a Client. Options are applied in order by New, and most map
// directly to the environment variables the spawned engine reads.
type Option func(*config)

// config is the resolved client configuration.
type config struct {
	binaryPath      string
	allowDownload   bool
	env             map[string]string
	logger          *slog.Logger
	httpClient      *http.Client
	startTimeout    time.Duration
	shutdownTimeout time.Duration
}

func defaultConfig() config {
	return config{
		allowDownload:   true,
		env:             map[string]string{},
		startTimeout:    15 * time.Second,
		shutdownTimeout: 10 * time.Second,
	}
}

// setEnv records an environment variable for the spawned engine.
func (c *config) setEnv(key, value string) {
	if c.env == nil {
		c.env = map[string]string{}
	}
	c.env[key] = value
}

// WithBinary sets an explicit path to the OpenSMTP core binary, taking
// precedence over the OPENSMTP_BINARY environment variable, a PATH lookup, and
// the cached download.
func WithBinary(path string) Option {
	return func(c *config) { c.binaryPath = path }
}

// WithAllowDownload controls whether the client may download the core binary
// from GitHub Releases when it is not found locally. It is enabled by default;
// pass false to fail fast instead in locked-down environments.
func WithAllowDownload(allow bool) Option {
	return func(c *config) { c.allowDownload = allow }
}

// WithStrategy sets the default sending strategy: "direct", "relay", or "auto".
func WithStrategy(strategy string) Option {
	return func(c *config) { c.setEnv("OPENSMTP_STRATEGY", strategy) }
}

// WithRelay configures the SMTP relay host and credentials. It implies relay is
// available; combine with WithStrategy("relay") to force it or "auto" to fall
// back to it.
func WithRelay(host, username, password string) Option {
	return func(c *config) {
		c.setEnv("OPENSMTP_RELAY_HOST", host)
		c.setEnv("OPENSMTP_RELAY_USERNAME", username)
		c.setEnv("OPENSMTP_RELAY_PASSWORD", password)
	}
}

// WithRelayPort sets the relay port. The engine defaults to 587.
func WithRelayPort(port int) Option {
	return func(c *config) { c.setEnv("OPENSMTP_RELAY_PORT", strconv.Itoa(port)) }
}

// WithRelayTLS sets the relay TLS mode: "starttls", "tls" (implicit, port 465),
// or "none".
func WithRelayTLS(mode string) Option {
	return func(c *config) { c.setEnv("OPENSMTP_RELAY_TLS", mode) }
}

// WithDKIM configures DKIM signing from a PEM private key file. Domain defaults
// to the From domain and selector defaults to "default" when left empty.
func WithDKIM(keyPath, domain, selector string) Option {
	return func(c *config) {
		c.setEnv("OPENSMTP_DKIM_PRIVATE_KEY", keyPath)
		if domain != "" {
			c.setEnv("OPENSMTP_DKIM_DOMAIN", domain)
		}
		if selector != "" {
			c.setEnv("OPENSMTP_DKIM_SELECTOR", selector)
		}
	}
}

// WithDKIMKeyPEM configures DKIM signing from an inline PEM key, for secret
// managers that expose no filesystem.
func WithDKIMKeyPEM(pem, domain, selector string) Option {
	return func(c *config) {
		c.setEnv("OPENSMTP_DKIM_PRIVATE_KEY_PEM", pem)
		if domain != "" {
			c.setEnv("OPENSMTP_DKIM_DOMAIN", domain)
		}
		if selector != "" {
			c.setEnv("OPENSMTP_DKIM_SELECTOR", selector)
		}
	}
}

// WithConcurrency sets how many sends to distinct domains may run in parallel.
// The engine defaults to 8. Parallelism is scoped per destination domain, so
// two messages to the same domain still serialize behind its rate limiter.
func WithConcurrency(n int) Option {
	return func(c *config) { c.setEnv("OPENSMTP_CONCURRENCY", strconv.Itoa(n)) }
}

// WithHost overrides the HTTP bind address. It defaults to 127.0.0.1 and should
// stay on loopback outside of the Docker sidecar case.
func WithHost(host string) Option {
	return func(c *config) { c.setEnv("OPENSMTP_HOST", host) }
}

// WithPort pins the HTTP port. The default of 0 lets the kernel assign a free
// one, which the client learns from the handshake.
func WithPort(port int) Option {
	return func(c *config) { c.setEnv("OPENSMTP_PORT", strconv.Itoa(port)) }
}

// WithAuthToken overrides the handshake bearer token. This is how the Docker
// sidecar shares a secret out of band; a locally spawned engine generates its
// own token and needs no override.
func WithAuthToken(token string) Option {
	return func(c *config) { c.setEnv("OPENSMTP_AUTH_TOKEN", token) }
}

// WithTLSPolicy sets the outbound TLS policy: "opportunistic" or "required".
func WithTLSPolicy(policy string) Option {
	return func(c *config) { c.setEnv("OPENSMTP_TLS_POLICY", policy) }
}

// WithHELOHost sets the EHLO name presented to remote servers. For direct mode
// to be trusted it must match the sending IP's PTR record.
func WithHELOHost(host string) Option {
	return func(c *config) { c.setEnv("OPENSMTP_HELO_HOST", host) }
}

// WithMaxRetries sets how many attempts a retryable failure gets.
func WithMaxRetries(n int) Option {
	return func(c *config) { c.setEnv("OPENSMTP_MAX_RETRIES", strconv.Itoa(n)) }
}

// WithRetryBackoff sets the base backoff between retries; it doubles per
// attempt.
func WithRetryBackoff(d time.Duration) Option {
	return func(c *config) { c.setEnv("OPENSMTP_RETRY_BACKOFF_MS", msString(d)) }
}

// WithTimeout sets the per-send deadline enforced by the engine. Note that the
// context passed to each method also bounds the request independently.
func WithTimeout(d time.Duration) Option {
	return func(c *config) { c.setEnv("OPENSMTP_TIMEOUT_MS", msString(d)) }
}

// WithRateLimit sets a hard floor on the gap between sends. Zero (the default)
// leaves the engine's adaptive limiter in sole control.
func WithRateLimit(d time.Duration) Option {
	return func(c *config) { c.setEnv("OPENSMTP_RATE_LIMIT_MS", msString(d)) }
}

// WithAdaptiveRateLimiting toggles the engine's per-domain adaptive limiter,
// which learns limits from 4xx feedback. It is enabled by default.
func WithAdaptiveRateLimiting(enabled bool) Option {
	return func(c *config) { c.setEnv("OPENSMTP_RATE_ADAPTIVE", strconv.FormatBool(enabled)) }
}

// WithQueueMode sets the durability of the spool: "disk" (durable, the default)
// or "memory" (ephemeral).
func WithQueueMode(mode string) Option {
	return func(c *config) { c.setEnv("OPENSMTP_QUEUE_MODE", mode) }
}

// WithQueueDir sets the spool directory used when the queue mode is "disk".
func WithQueueDir(dir string) Option {
	return func(c *config) { c.setEnv("OPENSMTP_QUEUE_DIR", dir) }
}

// WithMaxMessageSize sets the maximum assembled message size in bytes; the
// engine rejects anything larger.
func WithMaxMessageSize(bytes int64) Option {
	return func(c *config) { c.setEnv("OPENSMTP_MAX_MESSAGE_SIZE", strconv.FormatInt(bytes, 10)) }
}

// WithWebhook configures a URL the engine POSTs delivery and bounce events to,
// signed with the given secret via HMAC-SHA256.
func WithWebhook(url, secret string) Option {
	return func(c *config) {
		c.setEnv("OPENSMTP_WEBHOOK_URL", url)
		if secret != "" {
			c.setEnv("OPENSMTP_WEBHOOK_SECRET", secret)
		}
	}
}

// WithConfigFile points the engine at a JSON configuration file.
func WithConfigFile(path string) Option {
	return func(c *config) { c.setEnv("OPENSMTP_CONFIG", path) }
}

// WithLogLevel sets the engine log level: "debug", "info", "warn", or "error".
func WithLogLevel(level string) Option {
	return func(c *config) { c.setEnv("OPENSMTP_LOG_LEVEL", level) }
}

// WithLogFormat sets the engine log format: "json" or "text".
func WithLogFormat(format string) Option {
	return func(c *config) { c.setEnv("OPENSMTP_LOG_FORMAT", format) }
}

// WithEnv sets an arbitrary environment variable on the spawned engine, an
// escape hatch for configuration not covered by a dedicated option.
func WithEnv(key, value string) Option {
	return func(c *config) { c.setEnv(key, value) }
}

// WithLogger routes the engine's post-handshake log lines to an slog.Logger.
// The client always drains the engine's stdout to avoid a pipe deadlock;
// supplying a logger is how you see what it emits.
func WithLogger(logger *slog.Logger) Option {
	return func(c *config) { c.logger = logger }
}

// WithHTTPClient supplies a custom http.Client for talking to the engine, for
// callers who want to control timeouts or transport pooling. The client is used
// for loopback traffic only.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *config) { c.httpClient = hc }
}

// WithStartTimeout bounds how long New waits for the engine's handshake before
// giving up. It defaults to 15 seconds.
func WithStartTimeout(d time.Duration) Option {
	return func(c *config) { c.startTimeout = d }
}

// WithShutdownTimeout bounds how long Close waits for the engine to drain after
// SIGTERM before killing it. It defaults to 10 seconds and is also passed to the
// engine as its own drain window.
func WithShutdownTimeout(d time.Duration) Option {
	return func(c *config) {
		c.shutdownTimeout = d
		c.setEnv("OPENSMTP_SHUTDOWN_TIMEOUT_MS", msString(d))
	}
}

// msString renders a duration as whole milliseconds.
func msString(d time.Duration) string {
	return strconv.FormatInt(d.Milliseconds(), 10)
}
