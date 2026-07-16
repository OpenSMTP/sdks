package opensmtp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestReadHandshake(t *testing.T) {
	in := "starting engine banner\r\n" +
		"READY_ON_PORT:54321\r\n" +
		"READY_TOKEN:deadbeef\r\n" +
		"{\"level\":\"info\"}\r\n"
	port, token, err := readHandshake(bufio.NewReader(strings.NewReader(in)))
	if err != nil {
		t.Fatalf("readHandshake: %v", err)
	}
	if port != "54321" {
		t.Errorf("port = %q, want 54321", port)
	}
	if token != "deadbeef" {
		t.Errorf("token = %q, want deadbeef", token)
	}
}

func TestReadHandshakeExitBeforeReady(t *testing.T) {
	_, _, err := readHandshake(bufio.NewReader(strings.NewReader("boom, crashed\n")))
	if err == nil {
		t.Fatal("expected error when handshake never completes")
	}
}

func TestSpawnHandshakeAndLifecycle(t *testing.T) {
	if fakeBinaryPath == "" {
		t.Skip("fake binary not built")
	}
	c, err := New(WithBinary(fakeBinaryPath), WithStartTimeout(10*time.Second))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx := context.Background()
	// Lazy start happens on first call.
	h, err := c.Health(ctx)
	if err != nil {
		t.Fatalf("Health (triggers spawn): %v", err)
	}
	if h.Status != "ready" {
		t.Errorf("status = %q, want ready", h.Status)
	}

	// The spawned engine's token is plumbed through: an authenticated send works.
	res, err := c.Send(ctx, Message{From: "a@b.com", To: []string{"c@d.com"}, TextBody: "x"})
	if err != nil {
		t.Fatalf("Send against spawned engine: %v", err)
	}
	if res.MessageID == "" {
		t.Error("expected a message id from the spawned engine")
	}

	if err := c.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	// Close is idempotent.
	if err := c.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}

func TestSpawnPassesEnv(t *testing.T) {
	if fakeBinaryPath == "" {
		t.Skip("fake binary not built")
	}
	c, err := New(
		WithBinary(fakeBinaryPath),
		WithStrategy("relay"),
		WithConcurrency(4),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	baseURL, _, err := c.ensureStarted(context.Background())
	if err != nil {
		t.Fatalf("ensureStarted: %v", err)
	}
	resp, err := http.Get(baseURL + "/_env")
	if err != nil {
		t.Fatalf("GET /_env: %v", err)
	}
	defer resp.Body.Close()
	var env map[string]string
	json.NewDecoder(resp.Body).Decode(&env)
	if env["OPENSMTP_STRATEGY"] != "relay" {
		t.Errorf("engine env STRATEGY = %q, want relay", env["OPENSMTP_STRATEGY"])
	}
	if env["OPENSMTP_CONCURRENCY"] != "4" {
		t.Errorf("engine env CONCURRENCY = %q, want 4", env["OPENSMTP_CONCURRENCY"])
	}
}

// captureHandler collects slog records for assertions.
type captureHandler struct {
	mu   *sync.Mutex
	msgs *[]string
}

func (h captureHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h captureHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	var sb strings.Builder
	sb.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		sb.WriteString(" " + a.Key + "=" + a.Value.String())
		return true
	})
	*h.msgs = append(*h.msgs, sb.String())
	return nil
}
func (h captureHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h captureHandler) WithGroup(string) slog.Handler      { return h }

func TestLoggerReceivesEngineLines(t *testing.T) {
	if fakeBinaryPath == "" {
		t.Skip("fake binary not built")
	}
	var mu sync.Mutex
	var msgs []string
	logger := slog.New(captureHandler{mu: &mu, msgs: &msgs})

	c, err := New(WithBinary(fakeBinaryPath), WithLogger(logger))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()
	if _, _, err := c.ensureStarted(context.Background()); err != nil {
		t.Fatalf("ensureStarted: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		found := false
		for _, m := range msgs {
			if strings.Contains(m, "engine.ready") {
				found = true
				break
			}
		}
		mu.Unlock()
		if found {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("logger never received the engine's post-handshake log line")
}

func TestResolveBinaryOrder(t *testing.T) {
	if fakeBinaryPath == "" {
		t.Skip("fake binary not built")
	}
	ctx := context.Background()

	// Explicit path wins.
	got, err := resolveBinary(ctx, fakeBinaryPath, false)
	if err != nil || got != fakeBinaryPath {
		t.Errorf("explicit path: got %q err %v", got, err)
	}

	// Explicit path that is not executable errors, without falling through.
	if _, err := resolveBinary(ctx, "/no/such/binary", false); err == nil {
		t.Error("expected error for bogus explicit path")
	}

	// OPENSMTP_BINARY env is used when no explicit path is given.
	t.Setenv("OPENSMTP_BINARY", fakeBinaryPath)
	got, err = resolveBinary(ctx, "", false)
	if err != nil || got != fakeBinaryPath {
		t.Errorf("env path: got %q err %v", got, err)
	}
}

func TestResolveBinaryNotFound(t *testing.T) {
	if _, err := exec.LookPath("opensmtp"); err == nil {
		t.Skip("an 'opensmtp' binary is on PATH; cannot test the not-found path")
	}
	// Point the cache dir somewhere empty so no previously downloaded binary is
	// found either.
	tmp := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", tmp)
	t.Setenv("HOME", tmp)
	t.Setenv("OPENSMTP_BINARY", "")

	if _, err := cachedBinaryPath(); err == nil {
		if _, statErr := os.Stat(mustCachedPath(t)); statErr == nil {
			t.Skip("a cached binary exists; cannot test the not-found path")
		}
	}

	_, err := resolveBinary(context.Background(), "", false)
	if !errors.Is(err, ErrBinaryNotFound) {
		t.Errorf("err = %v, want ErrBinaryNotFound", err)
	}
}

func mustCachedPath(t *testing.T) string {
	t.Helper()
	p, err := cachedBinaryPath()
	if err != nil {
		t.Fatalf("cachedBinaryPath: %v", err)
	}
	return p
}
