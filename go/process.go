package opensmtp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	handshakePortPrefix  = "READY_ON_PORT:"
	handshakeTokenPrefix = "READY_TOKEN:"
)

// process wraps a running engine subprocess and its handshake results.
type process struct {
	cmd   *exec.Cmd
	port  string
	token string

	stdin  io.WriteCloser
	logger *slog.Logger

	waitOnce sync.Once
	waitErr  error
	done     chan struct{}
}

// startProcess spawns the engine binary, reads its two handshake lines, and
// leaves a goroutine draining stdout so the pipe never deadlocks. On any failure
// before the handshake completes it surfaces the binary's stderr in the error,
// because a silent "connection refused" here is the worst debugging experience
// this system can produce.
func startProcess(ctx context.Context, binary string, env map[string]string, logger *slog.Logger, startTimeout time.Duration) (*process, error) {
	cmd := exec.Command(binary)
	cmd.Env = mergedEnv(env)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("opensmtp: stdout pipe: %w", err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("opensmtp: stdin pipe: %w", err)
	}
	var stderr strings.Builder
	cmd.Stderr = &limitedWriter{w: &stderr, limit: 64 << 10}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("opensmtp: starting %s: %w", binary, err)
	}

	p := &process{
		cmd:    cmd,
		stdin:  stdin,
		logger: logger,
		done:   make(chan struct{}),
	}

	// Read the handshake with a bounded deadline, honoring the caller's context.
	type hsResult struct {
		port, token string
		err         error
	}
	resCh := make(chan hsResult, 1)
	reader := bufio.NewReader(stdout)
	go func() {
		port, token, err := readHandshake(reader)
		resCh <- hsResult{port, token, err}
	}()

	timer := time.NewTimer(startTimeout)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		p.reap()
		return nil, fmt.Errorf("opensmtp: waiting for handshake: %w", ctx.Err())
	case <-timer.C:
		_ = cmd.Process.Kill()
		p.reap()
		return nil, fmt.Errorf("opensmtp: engine did not complete handshake within %s%s", startTimeout, stderrSuffix(stderr.String()))
	case r := <-resCh:
		if r.err != nil {
			_ = cmd.Process.Kill()
			p.reap()
			if errors.Is(r.err, io.EOF) || errors.Is(r.err, io.ErrUnexpectedEOF) {
				return nil, fmt.Errorf("opensmtp: engine exited before handshake%s", stderrSuffix(stderr.String()))
			}
			return nil, fmt.Errorf("opensmtp: reading handshake: %w%s", r.err, stderrSuffix(stderr.String()))
		}
		p.port = r.port
		p.token = r.token
	}

	// Keep draining stdout after the handshake, routing lines to the logger.
	go p.drain(reader)
	return p, nil
}

// readHandshake consumes lines until both handshake fields are seen. Lines
// before them (banner text) are tolerated and ignored.
func readHandshake(r *bufio.Reader) (port, token string, err error) {
	for port == "" || token == "" {
		line, readErr := r.ReadString('\n')
		if trimmed := strings.TrimRight(line, "\r\n"); trimmed != "" {
			switch {
			case strings.HasPrefix(trimmed, handshakePortPrefix):
				port = strings.TrimSpace(strings.TrimPrefix(trimmed, handshakePortPrefix))
			case strings.HasPrefix(trimmed, handshakeTokenPrefix):
				token = strings.TrimSpace(strings.TrimPrefix(trimmed, handshakeTokenPrefix))
			}
		}
		if readErr != nil {
			if readErr == io.EOF && port != "" && token != "" {
				break
			}
			return "", "", readErr
		}
	}
	return port, token, nil
}

// drain reads the rest of stdout for the process lifetime, emitting each line to
// the logger. Draining is mandatory even without a logger: a full pipe buffer
// deadlocks the engine.
func (p *process) drain(r *bufio.Reader) {
	for {
		line, err := r.ReadString('\n')
		if trimmed := strings.TrimRight(line, "\r\n"); trimmed != "" && p.logger != nil {
			p.logLine(trimmed)
		}
		if err != nil {
			return
		}
	}
}

// logLine forwards one structured engine log line to the slog.Logger, parsing
// the JSON shape when possible and falling back to a raw message otherwise.
func (p *process) logLine(line string) {
	var rec map[string]any
	if err := json.Unmarshal([]byte(line), &rec); err != nil {
		p.logger.Info("opensmtp engine", "line", line)
		return
	}
	level := slog.LevelInfo
	if lv, ok := rec["level"].(string); ok {
		switch strings.ToLower(lv) {
		case "debug":
			level = slog.LevelDebug
		case "warn", "warning":
			level = slog.LevelWarn
		case "error":
			level = slog.LevelError
		}
	}
	attrs := make([]any, 0, len(rec)*2)
	for k, v := range rec {
		if k == "level" {
			continue
		}
		attrs = append(attrs, k, v)
	}
	p.logger.Log(context.Background(), level, "opensmtp engine", attrs...)
}

// baseURL is the loopback HTTP endpoint the engine bound to.
func (p *process) baseURL() string {
	return "http://127.0.0.1:" + p.port
}

// shutdown asks the engine to stop, waits up to timeout for it to drain, then
// kills it. Closing stdin is the portable shutdown signal; on Unix a SIGTERM is
// also sent.
func (p *process) shutdown(timeout time.Duration) error {
	p.signalStop()
	if p.stdin != nil {
		_ = p.stdin.Close()
	}

	waitCh := make(chan error, 1)
	go func() { waitCh <- p.reap() }()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-waitCh:
		return err
	case <-timer.C:
		_ = p.cmd.Process.Kill()
		<-waitCh
		return fmt.Errorf("opensmtp: engine did not exit within %s; killed", timeout)
	}
}

// reap waits for the process exactly once and caches the result so concurrent
// shutdown paths do not race on Wait.
func (p *process) reap() error {
	p.waitOnce.Do(func() {
		p.waitErr = p.cmd.Wait()
		close(p.done)
	})
	<-p.done
	return p.waitErr
}

// mergedEnv overlays the configured variables onto the current environment.
func mergedEnv(extra map[string]string) []string {
	if len(extra) == 0 {
		return os.Environ()
	}
	base := os.Environ()
	out := make([]string, 0, len(base)+len(extra))
	for _, kv := range base {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		if _, override := extra[key]; override {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

func stderrSuffix(stderr string) string {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return ""
	}
	return "\nengine stderr:\n" + stderr
}

// limitedWriter caps how much stderr is retained, so a chatty crash cannot grow
// the buffer without bound.
type limitedWriter struct {
	w     io.Writer
	limit int
	n     int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n >= l.limit {
		return len(p), nil
	}
	room := l.limit - l.n
	if len(p) > room {
		_, _ = l.w.Write(p[:room])
		l.n = l.limit
		return len(p), nil
	}
	nn, err := l.w.Write(p)
	l.n += nn
	return len(p), err
}
