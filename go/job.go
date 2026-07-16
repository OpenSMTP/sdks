package opensmtp

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// Job status values reported by the engine's spool.
const (
	JobQueued   = "queued"
	JobSending  = "sending"
	JobSent     = "sent"
	JobFailed   = "failed"
	JobDeferred = "deferred"
)

// Job is a spooled or in-flight send. SendAsync and SendBatch return jobs; poll
// their state with Refresh or block until terminal with Wait.
type Job struct {
	// ID is the job identifier, a ULID assigned by the engine.
	ID string `json:"job_id"`
	// Status is the current state: queued, sending, sent, failed, or deferred.
	Status string `json:"status"`
	// MessageID is the message identifier assigned to the send.
	MessageID string `json:"message_id"`
	// Attempts is how many delivery attempts have been made.
	Attempts int `json:"attempts"`
	// NextAttemptAt is when the next retry is scheduled, for deferred jobs.
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`
	// Result carries the delivery outcome once the job reaches "sent".
	Result *SendResult `json:"result,omitempty"`
	// Error carries the failure detail once the job reaches "failed".
	Error *Error `json:"error,omitempty"`

	client *Client
}

// Terminal reports whether the job has reached a final state and will not change
// further.
func (j *Job) Terminal() bool {
	return j.Status == JobSent || j.Status == JobFailed
}

// Refresh re-fetches the job's current state from the engine and updates the
// receiver in place.
func (j *Job) Refresh(ctx context.Context) error {
	fresh, err := j.client.Job(ctx, j.ID)
	if err != nil {
		return err
	}
	*j = *fresh
	return nil
}

// Wait polls the job until it reaches a terminal state, the context is done, or
// an error occurs. It updates the receiver in place on each poll and returns the
// final status. Polling backs off from 200ms toward a 5s ceiling so a
// long-running job does not hammer the engine.
func (j *Job) Wait(ctx context.Context) error {
	const (
		start = 200 * time.Millisecond
		max   = 5 * time.Second
	)
	delay := start
	for {
		if err := j.Refresh(ctx); err != nil {
			return err
		}
		if j.Terminal() {
			return nil
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		if delay < max {
			delay *= 2
			if delay > max {
				delay = max
			}
		}
	}
}

// asyncResponse is the 202 body returned by an async send.
type asyncResponse struct {
	OK        bool   `json:"ok"`
	JobID     string `json:"job_id"`
	Status    string `json:"status"`
	MessageID string `json:"message_id"`
}

// SendAsync spools a message and returns immediately with a *Job instead of
// blocking until delivery resolves. Use it for bulk, where holding an HTTP
// connection open per message would be absurd. Poll the returned job with
// Refresh or Wait.
func (c *Client) SendAsync(ctx context.Context, msg Message) (*Job, error) {
	if err := msg.validate(); err != nil {
		return nil, err
	}
	var res asyncResponse
	if err := c.do(ctx, http.MethodPost, "/v1/send", msg.toWire(true), &res); err != nil {
		return nil, err
	}
	return &Job{
		ID:        res.JobID,
		Status:    res.Status,
		MessageID: res.MessageID,
		client:    c,
	}, nil
}

// batchResponse is the body returned by a batch send.
type batchResponse struct {
	OK   bool   `json:"ok"`
	Jobs []*Job `json:"jobs"`
}

// SendBatch spools an array of messages in a single request and returns one
// *Job per message. Each message is validated client-side first. This is the
// efficient path for bulk delivery.
func (c *Client) SendBatch(ctx context.Context, msgs []Message) ([]*Job, error) {
	if len(msgs) == 0 {
		return nil, errEmptyBatch
	}
	wire := make([]wireMessage, len(msgs))
	for i, m := range msgs {
		if err := m.validate(); err != nil {
			return nil, err
		}
		wire[i] = m.toWire(true)
	}
	var res batchResponse
	if err := c.do(ctx, http.MethodPost, "/v1/send/batch", map[string]any{"messages": wire}, &res); err != nil {
		return nil, err
	}
	for _, j := range res.Jobs {
		j.client = c
	}
	return res.Jobs, nil
}

// Job fetches the current state of a single job by ID.
func (c *Client) Job(ctx context.Context, id string) (*Job, error) {
	var j Job
	if err := c.do(ctx, http.MethodGet, "/v1/jobs/"+url.PathEscape(id), nil, &j); err != nil {
		return nil, err
	}
	j.client = c
	return &j, nil
}

// Jobs lists spooled and in-flight jobs. Pass a status such as JobQueued to
// filter, or "" for all.
func (c *Client) Jobs(ctx context.Context, status string) ([]*Job, error) {
	path := "/v1/jobs"
	if status != "" {
		path += "?status=" + url.QueryEscape(status)
	}
	var res struct {
		Jobs []*Job `json:"jobs"`
	}
	if err := c.do(ctx, http.MethodGet, path, nil, &res); err != nil {
		return nil, err
	}
	for _, j := range res.Jobs {
		j.client = c
	}
	return res.Jobs, nil
}

// Cancel cancels a job that has not yet been handed to a remote server. Jobs
// already delivered or in the DATA phase cannot be cancelled and return an
// error.
func (c *Client) Cancel(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v1/jobs/"+url.PathEscape(id), nil, nil)
}
