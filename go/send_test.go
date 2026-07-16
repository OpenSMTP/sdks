package opensmtp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSendSuccess(t *testing.T) {
	var gotBody wireMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("missing bearer token: %q", r.Header.Get("Authorization"))
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", ct)
		}
		json.NewDecoder(r.Body).Decode(&gotBody)
		json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "message_id": "<abc@x>", "strategy_used": "relay",
			"accepted": []string{"c@gmail.com"}, "attempts": 2,
			"tls": map[string]any{"used": true, "version": "TLS1.3", "verified": true},
		})
	}))
	defer srv.Close()

	c := serverClient(t, srv.URL)
	res, err := c.Send(context.Background(), Message{
		From: "n@x.com", To: []string{"c@gmail.com"}, Subject: "Hi", TextBody: "yo",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if res.MessageID != "<abc@x>" || res.StrategyUsed != "relay" || res.Attempts != 2 {
		t.Errorf("unexpected result: %+v", res)
	}
	if res.TLS == nil || !res.TLS.Used || res.TLS.Version != "TLS1.3" {
		t.Errorf("TLS info not parsed: %+v", res.TLS)
	}
	if gotBody.From != "n@x.com" || len(gotBody.To) != 1 {
		t.Errorf("server received wrong body: %+v", gotBody)
	}
}

func TestSendClientValidation(t *testing.T) {
	c := serverClient(t, "http://127.0.0.1:0")
	cases := []Message{
		{To: []string{"a@b.com"}, TextBody: "x"},   // no from
		{From: "a@b.com", TextBody: "x"},           // no recipients
		{From: "a@b.com", To: []string{"c@d.com"}}, // no body
	}
	for i, m := range cases {
		_, err := c.Send(context.Background(), m)
		if !errors.Is(err, ErrValidation) {
			t.Errorf("case %d: err = %v, want ErrValidation", i, err)
		}
	}
}

func TestSendDuplicateCID(t *testing.T) {
	c := serverClient(t, "http://127.0.0.1:0")
	_, err := c.Send(context.Background(), Message{
		From: "a@b.com", To: []string{"c@d.com"}, HTMLBody: "x",
		InlineImages: []InlineImage{{CID: "logo"}, {CID: "logo"}},
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("duplicate CID err = %v, want ErrValidation", err)
	}
}

func TestErrorCodeMapping(t *testing.T) {
	cases := []struct {
		code     string
		status   int
		sentinel error
		retry    bool
	}{
		{CodeValidation, 400, ErrValidation, false},
		{CodeAuthRequired, 401, ErrAuth, false},
		{CodeDNS, 502, ErrDNS, true},
		{CodeConnection, 502, ErrConnection, true},
		{CodeTLS, 502, ErrTLS, false},
		{CodeRelayAuth, 502, ErrRelayAuth, false},
		{CodeSMTPTemporary, 502, ErrSMTPTemporary, true},
		{CodeSMTPPermanent, 502, ErrSMTPPermanent, false},
		{CodeDKIM, 500, ErrDKIM, false},
		{CodeRateLimited, 429, ErrRateLimited, true},
		{CodeSuppressed, 409, ErrSuppressed, false},
		{CodeTimeout, 504, ErrTimeout, true},
		{CodeInternal, 500, ErrInternal, false},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				json.NewEncoder(w).Encode(map[string]any{
					"ok": false,
					"error": map[string]any{
						"code": tc.code, "message": "boom", "retryable": tc.retry,
						"smtp_code": 550, "smtp_enhanced": "5.1.1", "recipient": "x@y.com",
					},
				})
			}))
			defer srv.Close()

			c := serverClient(t, srv.URL)
			_, err := c.Send(context.Background(), Message{From: "a@b.com", To: []string{"c@d.com"}, TextBody: "x"})
			if !errors.Is(err, tc.sentinel) {
				t.Fatalf("err = %v, not Is(%v)", err, tc.sentinel)
			}
			var apiErr *Error
			if !errors.As(err, &apiErr) {
				t.Fatalf("err not *Error: %v", err)
			}
			if apiErr.Retryable != tc.retry {
				t.Errorf("Retryable = %v, want %v", apiErr.Retryable, tc.retry)
			}
			if apiErr.HTTPStatus != tc.status {
				t.Errorf("HTTPStatus = %d, want %d", apiErr.HTTPStatus, tc.status)
			}
			if apiErr.SMTPCode != 550 || apiErr.Enhanced != "5.1.1" {
				t.Errorf("smtp detail lost: %+v", apiErr)
			}
		})
	}
}

func TestPartialDelivery207(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		json.NewEncoder(w).Encode(map[string]any{
			"ok": false, "code": "PARTIAL_DELIVERY", "message_id": "<m@x>",
			"accepted": []string{"good@x.com"},
			"rejected": []map[string]any{{"recipient": "bad@x.com", "smtp_code": 550, "message": "nope"}},
		})
	}))
	defer srv.Close()

	c := serverClient(t, srv.URL)
	_, err := c.Send(context.Background(), Message{From: "a@b.com", To: []string{"good@x.com", "bad@x.com"}, TextBody: "x"})
	var pde *PartialDeliveryError
	if !errors.As(err, &pde) {
		t.Fatalf("err = %v, want *PartialDeliveryError", err)
	}
	if !errors.Is(err, ErrPartialDelivery) {
		t.Error("partial delivery should match ErrPartialDelivery")
	}
	if len(pde.Accepted) != 1 || len(pde.Rejected) != 1 || pde.Rejected[0].Recipient != "bad@x.com" {
		t.Errorf("partial lists wrong: %+v", pde)
	}
}

func TestAttachmentEncoding(t *testing.T) {
	raw := []byte("hello attachment bytes")
	var got wireMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "message_id": "<x>"})
	}))
	defer srv.Close()

	c := serverClient(t, srv.URL)
	_, err := c.Send(context.Background(), Message{
		From: "a@b.com", To: []string{"c@d.com"}, TextBody: "body",
		Attachments: []Attachment{
			{Filename: "a.txt", Content: raw},
			{Filename: "b.pdf", Path: "/tmp/b.pdf"},
		},
		InlineImages: []InlineImage{{CID: "logo", Filename: "l.png", Content: []byte("png")}},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(got.Attachments) != 2 {
		t.Fatalf("want 2 attachments, got %d", len(got.Attachments))
	}
	decoded, err := base64.StdEncoding.DecodeString(got.Attachments[0].Content)
	if err != nil || string(decoded) != string(raw) {
		t.Errorf("attachment 0 base64 round-trip failed: %q err=%v", got.Attachments[0].Content, err)
	}
	if got.Attachments[1].Path != "/tmp/b.pdf" || got.Attachments[1].Content != "" {
		t.Errorf("path attachment mis-encoded: %+v", got.Attachments[1])
	}
	if got.InlineImages[0].CID != "logo" || got.InlineImages[0].Content == "" {
		t.Errorf("inline image mis-encoded: %+v", got.InlineImages[0])
	}
}

func TestRender(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/render" {
			t.Errorf("path = %s, want /v1/render", r.URL.Path)
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "message_id": "<m>", "size_bytes": 42, "mime": "From: x"})
	}))
	defer srv.Close()

	c := serverClient(t, srv.URL)
	res, err := c.Render(context.Background(), Message{From: "a@b.com", To: []string{"c@d.com"}, TextBody: "x"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if res.SizeBytes != 42 || res.MIME != "From: x" {
		t.Errorf("render result wrong: %+v", res)
	}
}

func TestContextCancellation(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer srv.Close()
	defer close(release)

	c := serverClient(t, srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := c.Send(ctx, Message{From: "a@b.com", To: []string{"c@d.com"}, TextBody: "x"})
	if err == nil {
		t.Fatal("expected context error, got nil")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want context.DeadlineExceeded", err)
	}
	if time.Since(start) > time.Second {
		t.Error("Send did not honor the context deadline promptly")
	}
}

func TestConcurrentSend(t *testing.T) {
	var count int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&count, 1)
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "message_id": "<x>"})
	}))
	defer srv.Close()

	c := serverClient(t, srv.URL)
	const n = 50
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.Send(context.Background(), Message{From: "a@b.com", To: []string{"c@d.com"}, TextBody: "x"})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent Send error: %v", err)
		}
	}
	if atomic.LoadInt64(&count) != n {
		t.Errorf("server saw %d requests, want %d", count, n)
	}
}

func TestSendBatchAndAsyncJobPolling(t *testing.T) {
	var poll int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/send/batch":
			var body struct {
				Messages []wireMessage `json:"messages"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			jobs := make([]map[string]any, len(body.Messages))
			for i := range body.Messages {
				jobs[i] = map[string]any{"job_id": "job-" + string(rune('a'+i)), "status": "queued"}
			}
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "jobs": jobs})
		case r.URL.Path == "/v1/send" && r.Method == http.MethodPost:
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "job_id": "async-1", "status": "queued", "message_id": "<m>"})
		case r.URL.Path == "/v1/jobs/async-1":
			// First poll: still sending. Second: done.
			if atomic.AddInt32(&poll, 1) < 2 {
				json.NewEncoder(w).Encode(map[string]any{"job_id": "async-1", "status": "sending", "attempts": 1})
			} else {
				json.NewEncoder(w).Encode(map[string]any{
					"job_id": "async-1", "status": "sent", "attempts": 1,
					"result": map[string]any{"ok": true, "message_id": "<m>", "strategy_used": "direct"},
				})
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := serverClient(t, srv.URL)

	jobs, err := c.SendBatch(context.Background(), []Message{
		{From: "a@b.com", To: []string{"c@d.com"}, TextBody: "1"},
		{From: "a@b.com", To: []string{"e@f.com"}, TextBody: "2"},
	})
	if err != nil {
		t.Fatalf("SendBatch: %v", err)
	}
	if len(jobs) != 2 || jobs[0].ID != "job-a" || jobs[1].ID != "job-b" {
		t.Errorf("batch jobs wrong: %+v", jobs)
	}

	job, err := c.SendAsync(context.Background(), Message{From: "a@b.com", To: []string{"c@d.com"}, TextBody: "x"})
	if err != nil {
		t.Fatalf("SendAsync: %v", err)
	}
	if job.ID != "async-1" || job.Status != "queued" {
		t.Errorf("async job wrong: %+v", job)
	}
	if err := job.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if !job.Terminal() || job.Status != JobSent {
		t.Errorf("job did not reach sent: %+v", job)
	}
	if job.Result == nil || job.Result.MessageID != "<m>" {
		t.Errorf("job result missing: %+v", job.Result)
	}
}

func TestSendBatchEmpty(t *testing.T) {
	c := serverClient(t, "http://127.0.0.1:0")
	_, err := c.SendBatch(context.Background(), nil)
	if !errors.Is(err, errEmptyBatch) {
		t.Errorf("empty batch err = %v, want errEmptyBatch", err)
	}
}

func TestJobsListAndCancel(t *testing.T) {
	var cancelled string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/jobs" && r.Method == http.MethodGet:
			if q := r.URL.Query().Get("status"); q != "queued" {
				t.Errorf("status filter = %q, want queued", q)
			}
			json.NewEncoder(w).Encode(map[string]any{"jobs": []map[string]any{{"job_id": "j1", "status": "queued"}}})
		case r.Method == http.MethodDelete:
			cancelled = r.URL.Path
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	c := serverClient(t, srv.URL)
	jobs, err := c.Jobs(context.Background(), "queued")
	if err != nil || len(jobs) != 1 || jobs[0].ID != "j1" {
		t.Fatalf("Jobs = %+v, err %v", jobs, err)
	}
	if err := c.Cancel(context.Background(), "j1"); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if cancelled != "/v1/jobs/j1" {
		t.Errorf("cancel hit %q, want /v1/jobs/j1", cancelled)
	}
}

func TestSuppressionHealthVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/suppression":
			json.NewEncoder(w).Encode(map[string]any{"entries": []map[string]any{{"recipient": "dead@x.com", "reason": "mailbox_not_found", "smtp_code": 550}}})
		case "/v1/health":
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": "ready", "uptime_s": 5, "version": "1.0.0"})
		case "/v1/version":
			json.NewEncoder(w).Encode(map[string]any{"version": "1.0.0", "commit": "abc", "os": "linux", "arch": "amd64"})
		}
	}))
	defer srv.Close()

	c := serverClient(t, srv.URL)
	sup, err := c.Suppression(context.Background())
	if err != nil || len(sup) != 1 || sup[0].Reason != "mailbox_not_found" {
		t.Fatalf("Suppression = %+v, err %v", sup, err)
	}
	h, err := c.Health(context.Background())
	if err != nil || h.Status != "ready" {
		t.Fatalf("Health = %+v, err %v", h, err)
	}
	v, err := c.Version(context.Background())
	if err != nil || v.Version != "1.0.0" || v.Arch != "amd64" {
		t.Fatalf("Version = %+v, err %v", v, err)
	}
}

func TestSendOnClosedClient(t *testing.T) {
	c := serverClient(t, "http://127.0.0.1:0")
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err := c.Send(context.Background(), Message{From: "a@b.com", To: []string{"c@d.com"}, TextBody: "x"})
	if !errors.Is(err, ErrClosed) {
		t.Errorf("Send after Close = %v, want ErrClosed", err)
	}
}
