package opensmtp

import (
	"context"
	"net/http"
)

// TLSInfo describes the transport security of a completed send.
type TLSInfo struct {
	Used     bool   `json:"used"`
	Version  string `json:"version"`
	Verified bool   `json:"verified"`
}

// SendResult is the outcome of a synchronous send.
type SendResult struct {
	// OK reports overall success.
	OK bool `json:"ok"`
	// MessageID is the RFC 5322 Message-ID assigned to the message.
	MessageID string `json:"message_id"`
	// StrategyUsed reports whether the message went out "direct" or "relay".
	// Under "auto" this is the only way to learn which path was taken.
	StrategyUsed string `json:"strategy_used"`
	// Accepted lists the recipients the destination accepted.
	Accepted []string `json:"accepted"`
	// MXHost is the mail exchanger the message was delivered to, in direct mode.
	MXHost string `json:"mx_host"`
	// Attempts is how many delivery attempts were made.
	Attempts int `json:"attempts"`
	// DurationMS is how long the send took, in milliseconds.
	DurationMS int `json:"duration_ms"`
	// DKIMSigned reports whether the message carried a DKIM signature.
	DKIMSigned bool `json:"dkim_signed"`
	// TLS describes the transport security used.
	TLS *TLSInfo `json:"tls,omitempty"`
	// IdempotentReplay is true when this result was replayed from a prior send
	// with the same idempotency key rather than sent again.
	IdempotentReplay bool `json:"idempotent_replay,omitempty"`
}

// RenderResult is the assembled MIME message returned by Render, produced
// without sending anything.
type RenderResult struct {
	OK        bool   `json:"ok"`
	MessageID string `json:"message_id"`
	SizeBytes int    `json:"size_bytes"`
	// MIME is the full assembled message, byte-identical to what would be sent.
	MIME string `json:"mime"`
}

// Send builds and delivers a message synchronously, blocking until delivery
// resolves. It honors the context's deadline and cancellation.
//
// On a fully successful send it returns a *SendResult. On failure it returns a
// typed error: *Error for a whole-message failure (test its Code or use
// errors.Is against the sentinels), or *PartialDeliveryError when some
// recipients were accepted and others rejected.
func (c *Client) Send(ctx context.Context, msg Message) (*SendResult, error) {
	if err := msg.validate(); err != nil {
		return nil, err
	}
	var res SendResult
	if err := c.do(ctx, http.MethodPost, "/v1/send", msg.toWire(false), &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Render builds the full MIME message and returns it without connecting to
// anything. It performs the same validation and construction as Send, so it is
// how you unit-test templates and verify a payload in CI. Nothing leaves the
// machine.
func (c *Client) Render(ctx context.Context, msg Message) (*RenderResult, error) {
	if err := msg.validate(); err != nil {
		return nil, err
	}
	var res RenderResult
	if err := c.do(ctx, http.MethodPost, "/v1/render", msg.toWire(false), &res); err != nil {
		return nil, err
	}
	return &res, nil
}
