package opensmtp

import (
	"context"
	"net/http"
	"time"
)

// SuppressionEntry is one address on the local hard-bounce suppression list,
// with the reason it was added.
type SuppressionEntry struct {
	Recipient string     `json:"recipient"`
	Reason    string     `json:"reason"`
	SMTPCode  int        `json:"smtp_code"`
	Enhanced  string     `json:"smtp_enhanced"`
	AddedAt   *time.Time `json:"added_at,omitempty"`
}

// Suppression returns the local hard-bounce suppression list. Sends to these
// addresses fail fast with ErrSuppressed unless Message.SkipSuppression is set.
// The list stays local and never phones home.
func (c *Client) Suppression(ctx context.Context) ([]SuppressionEntry, error) {
	var res struct {
		Entries []SuppressionEntry `json:"entries"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/suppression", nil, &res); err != nil {
		return nil, err
	}
	return res.Entries, nil
}

// HealthStatus is the engine's liveness and readiness snapshot.
type HealthStatus struct {
	OK bool `json:"ok"`
	// Status is "ready" normally and "draining" after a shutdown signal.
	Status   string `json:"status"`
	UptimeS  int    `json:"uptime_s"`
	InFlight int    `json:"in_flight"`
	Version  string `json:"version"`
}

// Health reports the engine's liveness and readiness. It requires no auth on the
// wire but still starts the engine if it is not yet running.
func (c *Client) Health(ctx context.Context) (*HealthStatus, error) {
	var res HealthStatus
	if err := c.do(ctx, http.MethodGet, "/v1/health", nil, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// VersionInfo is the engine's build metadata.
type VersionInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	BuiltAt string `json:"built_at"`
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

// Version returns the engine's build metadata.
func (c *Client) Version(ctx context.Context) (*VersionInfo, error) {
	var res VersionInfo
	if err := c.do(ctx, http.MethodGet, "/v1/version", nil, &res); err != nil {
		return nil, err
	}
	return &res, nil
}
