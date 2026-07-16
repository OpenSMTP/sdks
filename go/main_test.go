package opensmtp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// fakeBinaryPath points at a compiled stand-in for the core engine. It prints
// the protocol handshake and serves a minimal HTTP API, letting the spawn,
// handshake, lifecycle, and drain paths be exercised end to end without the real
// engine.
var fakeBinaryPath string

// fakeBinarySource is a self-contained engine stand-in built in TestMain. It
// binds a loopback port, emits the two handshake lines, serves health/version
// and a canned /v1/send, echoes its OPENSMTP_* environment on /_env, and exits
// cleanly on SIGTERM or a closed stdin.
const fakeBinarySource = `package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

func main() {
	token := os.Getenv("OPENSMTP_AUTH_TOKEN")
	if token == "" {
		token = "fake-token-0123456789abcdef"
	}
	host := os.Getenv("OPENSMTP_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	ln, err := net.Listen("tcp", host+":0")
	if err != nil {
		fmt.Fprintln(os.Stderr, "listen:", err)
		os.Exit(1)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": "ready", "uptime_s": 1, "version": "1.0.0"})
	})
	mux.HandleFunc("/v1/version", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"version": "1.0.0", "os": "test", "arch": "test"})
	})
	mux.HandleFunc("/_env", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]string{}
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "OPENSMTP_") {
				if i := strings.IndexByte(kv, '='); i >= 0 {
					out[kv[:i]] = kv[i+1:]
				}
			}
		}
		json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("/v1/send", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(401)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": map[string]any{"code": "AUTH_REQUIRED", "message": "bad token"}})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "message_id": "<test@local>", "strategy_used": "direct",
			"accepted": []string{"a@b.com"}, "attempts": 1, "duration_ms": 1, "dkim_signed": false,
		})
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)

	fmt.Printf("READY_ON_PORT:%d\n", port)
	fmt.Printf("READY_TOKEN:%s\n", token)
	fmt.Println(` + "`" + `{"level":"info","event":"engine.ready"}` + "`" + `)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		io.Copy(io.Discard, os.Stdin)
		stop <- syscall.SIGTERM
	}()
	<-stop
	os.Exit(0)
}
`

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "opensmtp-fake-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "tempdir:", err)
		os.Exit(1)
	}
	defer os.RemoveAll(dir)

	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(fakeBinarySource), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write source:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module fakeengine\n\ngo 1.21\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write go.mod:", err)
		os.Exit(1)
	}

	out := filepath.Join(dir, "fakeengine")
	if os.PathSeparator == '\\' {
		out += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", out, ".")
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintln(os.Stderr, "build fake engine:", err, string(b))
		os.Exit(1)
	}
	fakeBinaryPath = out

	os.Exit(m.Run())
}

// serverClient returns a Client pre-wired to an already-running HTTP endpoint,
// bypassing the subprocess spawn. It is the fixture for tests that drive the
// protocol against an httptest.Server.
func serverClient(t *testing.T, baseURL string) *Client {
	t.Helper()
	c, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	c.mu.Lock()
	c.started = true
	c.baseURL = baseURL
	c.token = "test-token"
	c.mu.Unlock()
	return c
}
