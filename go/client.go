package opensmtp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

// Client is a handle to a local OpenSMTP engine. It manages the engine as a
// child process and speaks the loopback HTTP protocol to it.
//
// A Client is safe for concurrent use by multiple goroutines. The engine is
// started lazily on the first call that needs it, so New never blocks on a
// subprocess; call Close to shut the engine down when you are done.
//
//	client, err := opensmtp.New(
//	    opensmtp.WithStrategy("auto"),
//	    opensmtp.WithRelay("smtp.example.com", "user", "pass"),
//	)
//	if err != nil {
//	    return err
//	}
//	defer client.Close()
//
//	res, err := client.Send(ctx, opensmtp.Message{
//	    From:     "noreply@mycompany.com",
//	    To:       []string{"customer@gmail.com"},
//	    Subject:  "Welcome",
//	    TextBody: "Thanks for signing up.",
//	})
type Client struct {
	cfg   config
	httpc *http.Client

	mu      sync.Mutex
	started bool
	closed  bool
	proc    *process
	baseURL string
	token   string
}

// New constructs a Client with the given options. It does not spawn the engine;
// that happens on the first network call. New only fails if an option is
// internally inconsistent, which currently cannot happen, so the error return
// exists for forward compatibility and to keep call sites idiomatic.
func New(opts ...Option) (*Client, error) {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(&cfg)
	}

	hc := cfg.httpClient
	if hc == nil {
		hc = defaultHTTPClient()
	}

	return &Client{cfg: cfg, httpc: hc}, nil
}

// defaultHTTPClient builds a pooled client tuned for loopback traffic. There is
// no overall timeout because per-call deadlines come from the context; a global
// timeout would fight long synchronous sends.
func defaultHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        32,
			MaxIdleConnsPerHost: 32,
			IdleConnTimeout:     90 * time.Second,
			DialContext: (&net.Dialer{
				Timeout:   5 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
		},
	}
}

// ensureStarted spawns the engine once and returns its base URL and token. It is
// the single synchronization point for lifecycle: the mutex serializes the
// one-time spawn, after which baseURL and token are immutable until Close.
func (c *Client) ensureStarted(ctx context.Context) (baseURL, token string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return "", "", ErrClosed
	}
	if c.started {
		return c.baseURL, c.token, nil
	}

	binary, err := resolveBinary(ctx, c.cfg.binaryPath, c.cfg.allowDownload)
	if err != nil {
		return "", "", err
	}

	startCtx := ctx
	if c.cfg.startTimeout > 0 {
		var cancel context.CancelFunc
		startCtx, cancel = context.WithTimeout(ctx, c.cfg.startTimeout)
		defer cancel()
	}

	proc, err := startProcess(startCtx, binary, c.cfg.env, c.cfg.logger, c.cfg.startTimeout)
	if err != nil {
		return "", "", err
	}

	c.proc = proc
	c.baseURL = proc.baseURL()
	c.token = proc.token
	c.started = true
	return c.baseURL, c.token, nil
}

// Close shuts the engine down. It sends SIGTERM (and closes stdin), waits up to
// the shutdown timeout for in-flight sends to drain, then kills the process if
// it overruns. Close is idempotent and safe to defer; calling it on a client
// that never started the engine is a no-op.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil
	}
	c.closed = true

	c.httpc.CloseIdleConnections()

	if !c.started || c.proc == nil {
		return nil
	}
	return c.proc.shutdown(c.cfg.shutdownTimeout)
}

// do performs a single JSON request against the engine and decodes a successful
// response into out. It maps every non-success status onto a typed error: 207
// onto *PartialDeliveryError, and 4xx/5xx onto *Error carrying the protocol's
// error code. out may be nil for endpoints whose body is not needed.
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	baseURL, token, err := c.ensureStarted(ctx)
	if err != nil {
		return err
	}

	var reqBody io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("opensmtp: encoding request: %w", err)
		}
		reqBody = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, reqBody)
	if err != nil {
		return fmt.Errorf("opensmtp: building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpc.Do(req)
	if err != nil {
		return fmt.Errorf("opensmtp: request to engine failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return fmt.Errorf("opensmtp: reading response: %w", err)
	}

	switch {
	case resp.StatusCode == http.StatusMultiStatus: // 207
		return decodePartial(data)
	case resp.StatusCode >= 400:
		return decodeError(resp.StatusCode, data)
	}

	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("opensmtp: decoding response: %w", err)
		}
	}
	return nil
}

// decodeError parses the standard error envelope into an *Error.
func decodeError(status int, data []byte) error {
	var env struct {
		OK    bool `json:"ok"`
		Error struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			Retryable bool   `json:"retryable"`
			SMTPCode  int    `json:"smtp_code"`
			Enhanced  string `json:"smtp_enhanced"`
			Recipient string `json:"recipient"`
			Attempts  int    `json:"attempts"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &env); err != nil || env.Error.Code == "" {
		// The engine should always send the envelope, but never leave the caller
		// with a bare status and no typed error.
		return &Error{
			Code:       CodeInternal,
			Message:    fmt.Sprintf("unexpected status %d: %s", status, truncate(string(data), 512)),
			HTTPStatus: status,
		}
	}
	return &Error{
		Code:       env.Error.Code,
		Message:    env.Error.Message,
		Retryable:  env.Error.Retryable,
		SMTPCode:   env.Error.SMTPCode,
		Enhanced:   env.Error.Enhanced,
		Recipient:  env.Error.Recipient,
		Attempts:   env.Error.Attempts,
		HTTPStatus: status,
	}
}

// decodePartial parses the 207 partial-delivery body into a
// *PartialDeliveryError.
func decodePartial(data []byte) error {
	var env struct {
		MessageID string              `json:"message_id"`
		Accepted  []string            `json:"accepted"`
		Rejected  []RejectedRecipient `json:"rejected"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return fmt.Errorf("opensmtp: decoding partial-delivery response: %w", err)
	}
	return &PartialDeliveryError{
		Accepted:  env.Accepted,
		Rejected:  env.Rejected,
		MessageID: env.MessageID,
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
