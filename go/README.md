<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/OpenSMTP/.github/main/assets/logo-wordmark-ondark.png">
    <img alt="OpenSMTP" src="https://raw.githubusercontent.com/OpenSMTP/.github/main/assets/logo-wordmark-onlight.png" width="360">
  </picture>
</p>

# OpenSMTP for Go

[![Go Reference](https://pkg.go.dev/badge/github.com/opensmtp/opensmtp.svg)](https://pkg.go.dev/github.com/opensmtp/opensmtp)
[![Go Report Card](https://goreportcard.com/badge/github.com/opensmtp/opensmtp)](https://goreportcard.com/report/github.com/opensmtp/opensmtp)
[![CI](https://github.com/opensmtp/opensmtp/actions/workflows/ci.yml/badge.svg)](https://github.com/opensmtp/opensmtp/actions)
[![Latest tag](https://img.shields.io/github/v/tag/opensmtp/opensmtp?label=release&sort=semver)](https://github.com/opensmtp/opensmtp/tags)
[![Go Version](https://img.shields.io/github/go-mod/go-version/opensmtp/opensmtp)](https://go.dev/dl/)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

`opensmtp` is the idiomatic Go client for **OpenSMTP**: a self-hosted mail delivery
engine for developers who want the reliability of modern email infrastructure (durable
queues, DKIM, smart retries, bounce handling) without relying on third-party email
platforms. It manages a portable engine binary that speaks SMTP directly to recipient
servers - no cloud API, no monthly bill, no vendor lock-in.
This package manages that binary for you and gives you a small, context-first,
strongly-typed API.

```go
client, _ := opensmtp.New(opensmtp.WithStrategy("auto"))
defer client.Close()

res, err := client.Send(ctx, opensmtp.Message{
    From:     "noreply@mycompany.com",
    To:       []string{"customer@gmail.com"},
    Subject:  "Welcome",
    TextBody: "Thanks for signing up.",
    HTMLBody: "<h1>Welcome!</h1>",
})
```

---

## What it is, and how it differs from the core binary

OpenSMTP has two pieces:

| | Repo | What it is |
| :--- | :--- | :--- |
| **Engine** | [`github.com/opensmtp/core`](https://github.com/opensmtp/core) | The mail engine: a single Go binary that builds MIME, resolves MX records, negotiates TLS, signs with DKIM, and speaks SMTP to the world. |
| **This SDK** | `github.com/opensmtp/opensmtp` | A thin, idiomatic Go client. It **spawns the engine as a subprocess** and talks to it over loopback HTTP. It does not reimplement SMTP. |

You do not install the engine separately. The client finds it for you - from an
explicit path, the `OPENSMTP_BINARY` environment variable, your `PATH`, or a
checksum-verified download into your user cache. The result is the same
one-import ergonomics the Python and Node SDKs give, native to Go: functional
options, `context.Context` on every call, typed errors that work with
`errors.Is`/`errors.As`, and a `Client` that is safe for concurrent use.

The communication path never leaves your machine until the engine itself opens
an SMTP connection to the outside world:

```
  your Go app                 opensmtp SDK              core engine                the internet
 +------------+   HTTP over  +------------+  spawns   +------------+   SMTP     +---------------+
 | client.Send+------------->|  net/http  +---------->| MIME + MX  +----------->| gmail-smtp-in |
 |  (Message) |  127.0.0.1   |  os/exec   |  stdout   | TLS + DKIM |  port 25   |  .l.google... |
 +------------+              +------------+ handshake +------------+  /587      +---------------+
```

---

## Install

```sh
go get github.com/opensmtp/opensmtp
```

Requires Go 1.21 or newer. The SDK has **zero third-party dependencies** - only
the Go standard library.

---

## Quickstart

```go
package main

import (
    "context"
    "log"

    "github.com/opensmtp/opensmtp"
)

func main() {
    client, err := opensmtp.New(opensmtp.WithStrategy("auto"))
    if err != nil {
        log.Fatal(err)
    }
    defer client.Close()

    res, err := client.Send(context.Background(), opensmtp.Message{
        From:     "noreply@mycompany.com",
        To:       []string{"customer@gmail.com"},
        Subject:  "Welcome",
        TextBody: "Thanks for signing up.",
    })
    if err != nil {
        log.Fatal(err)
    }
    log.Printf("delivered %s via %s", res.MessageID, res.StrategyUsed)
}
```

The engine starts lazily on your first call and shuts down on `Close`. Create one
client and share it - it is safe for concurrent use.

---

## API

### Methods

| Method | Purpose |
| :--- | :--- |
| `Send(ctx, msg) (*SendResult, error)` | Build and deliver a message synchronously, blocking until delivery resolves. |
| `SendAsync(ctx, msg) (*Job, error)` | Spool a message and return immediately with a job to poll. |
| `SendBatch(ctx, []msg) ([]*Job, error)` | Spool many messages in one request. |
| `Render(ctx, msg) (*RenderResult, error)` | Build the full MIME message and return it **without sending**. |
| `Job(ctx, id) (*Job, error)` | Fetch one job's current state. |
| `Jobs(ctx, status) ([]*Job, error)` | List spooled/in-flight jobs, optionally filtered by status. |
| `Cancel(ctx, id) error` | Cancel a job not yet handed to a remote server. |
| `Suppression(ctx) ([]SuppressionEntry, error)` | Read the local hard-bounce suppression list. |
| `Health(ctx) (*HealthStatus, error)` | Liveness and readiness. |
| `Version(ctx) (*VersionInfo, error)` | Engine build metadata. |
| `Close() error` | Drain in-flight sends and shut the engine down. |

`*Job` additionally offers `Refresh(ctx)`, `Wait(ctx)` (poll to a terminal state
with backoff), and `Terminal()`.

### The `Message`

```go
opensmtp.Message{
    From:       "noreply@mycompany.com", // required, addr-spec, no display name
    FromName:   "My Company",            // optional display name
    To:         []string{"a@x.com"},     // required, 1+
    CC:         []string{"b@x.com"},
    BCC:        []string{"c@x.com"},
    ReplyTo:    "support@mycompany.com",
    ReturnPath: "bounces@mycompany.com",

    Subject:  "Welcome",
    TextBody: "plain text part",          // at least one body required
    HTMLBody: "<h1>html part</h1>",       // text auto-derived if omitted

    Headers:      map[string]string{"X-Campaign": "welcome"},
    Attachments:  []opensmtp.Attachment{{Filename: "a.pdf", Content: pdfBytes}},
    InlineImages: []opensmtp.InlineImage{{CID: "logo", Filename: "l.png", Content: pngBytes}},

    Strategy:        "auto",              // per-message override
    IdempotencyKey:  "order-1234",
    SkipSuppression: false,
    Unsubscribe:     &opensmtp.Unsubscribe{URL: "https://x.com/u/abc"},
    Tracking:        &opensmtp.Tracking{Opens: true, BaseURL: "https://track.x.com"},
}
```

An `Attachment` carries bytes inline via `Content`, **or** a filesystem path via
`Path` for the engine to stream from disk without buffering it in memory.

### Options

Options configure the spawned engine; each maps to an environment variable in the
protocol.

| Option | Effect |
| :--- | :--- |
| `WithStrategy(s)` | `"direct"`, `"relay"`, or `"auto"`. |
| `WithRelay(host, user, pass)` | Relay host and credentials. |
| `WithRelayPort(n)` / `WithRelayTLS(mode)` | Relay port; `"starttls"`/`"tls"`/`"none"`. |
| `WithDKIM(keyPath, domain, selector)` | DKIM signing from a PEM file. |
| `WithDKIMKeyPEM(pem, domain, selector)` | DKIM signing from an inline PEM. |
| `WithConcurrency(n)` | Parallel sends across distinct domains (default 8). |
| `WithTimeout(d)` | Per-send deadline enforced by the engine. |
| `WithMaxRetries(n)` / `WithRetryBackoff(d)` | Retry policy for retryable failures. |
| `WithRateLimit(d)` / `WithAdaptiveRateLimiting(b)` | Hard floor; per-domain adaptive limiter. |
| `WithTLSPolicy(p)` / `WithHELOHost(h)` | `"opportunistic"`/`"required"`; EHLO name. |
| `WithQueueMode(m)` / `WithQueueDir(d)` | `"disk"` (durable) or `"memory"`; spool location. |
| `WithMaxMessageSize(n)` | Reject payloads larger than `n` bytes. |
| `WithWebhook(url, secret)` | POST delivery/bounce events, HMAC-signed. |
| `WithHost(h)` / `WithPort(n)` / `WithAuthToken(t)` | HTTP bind and token (Docker sidecar). |
| `WithBinary(path)` / `WithAllowDownload(b)` | Pin the engine path; toggle auto-download. |
| `WithLogger(*slog.Logger)` | Route the engine's structured logs to slog. |
| `WithLogLevel(l)` / `WithLogFormat(f)` | Engine log level and format. |
| `WithHTTPClient(hc)` | Custom `*http.Client` for loopback traffic. |
| `WithStartTimeout(d)` / `WithShutdownTimeout(d)` | Handshake and drain windows. |
| `WithConfigFile(path)` / `WithEnv(k, v)` | JSON config file; arbitrary env escape hatch. |

---

## Error handling

Every network method returns a typed error. Branch on the **code**, never on the
message string - the message is human-facing and may change.

```go
res, err := client.Send(ctx, msg)
switch {
case err == nil:
    log.Printf("delivered %s", res.MessageID)

case errors.Is(err, opensmtp.ErrSuppressed):
    // recipient hard-bounced before; do not mail them again

case errors.Is(err, opensmtp.ErrSMTPPermanent):
    // 5xx: mailbox gone or blocked - stop retrying

default:
    var apiErr *opensmtp.Error
    if errors.As(err, &apiErr) && apiErr.Retryable {
        // schedule a retry
    }
}
```

When some recipients are accepted and others rejected, `Send` returns a
`*PartialDeliveryError` - so you neither silently lose mail nor double-send on
retry:

```go
var pde *opensmtp.PartialDeliveryError
if errors.As(err, &pde) {
    log.Printf("%d accepted, %d rejected", len(pde.Accepted), len(pde.Rejected))
    for _, r := range pde.Rejected {
        log.Printf("  %s: %d %s", r.Recipient, r.SMTPCode, r.Message)
    }
}
```

### Error codes

| Code (`*Error.Code`) | Sentinel | Retryable | Meaning |
| :--- | :--- | :---: | :--- |
| `VALIDATION_ERROR` | `ErrValidation` | no | Malformed payload: bad address, both bodies empty, oversize. |
| `AUTH_REQUIRED` | `ErrAuth` | no | Missing or invalid bearer token. |
| `DNS_ERROR` | `ErrDNS` | yes | MX lookup failed or returned no usable host. |
| `CONNECTION_ERROR` | `ErrConnection` | yes | TCP connect failed or timed out (classic blocked port 25). |
| `TLS_ERROR` | `ErrTLS` | no | STARTTLS or certificate verification failed. |
| `RELAY_AUTH_ERROR` | `ErrRelayAuth` | no | Relay rejected the credentials. |
| `SMTP_TEMPORARY` | `ErrSMTPTemporary` | yes | Recipient returned 4xx after exhausting retries. |
| `SMTP_PERMANENT` | `ErrSMTPPermanent` | no | Recipient returned 5xx. |
| `DKIM_ERROR` | `ErrDKIM` | no | Signing key unreadable or unusable. |
| `RATE_LIMITED` | `ErrRateLimited` | yes | Local rate limiter shed the request. |
| `SUPPRESSED` | `ErrSuppressed` | no | Recipient is on the local suppression list. |
| `TIMEOUT` | `ErrTimeout` | yes | Operation exceeded the configured timeout. |
| `INTERNAL` | `ErrInternal` | no | Engine bug; should never surface. |

`*Error` carries `Code`, `Message`, `Retryable`, `SMTPCode`, `Enhanced`,
`Recipient`, `Attempts`, and `HTTPStatus`.

---

## Relay vs. direct

The `strategy` decides how mail leaves the machine:

- **`direct`** - the engine resolves the recipient's MX and connects on port 25.
  Free and unmediated, but it requires a public IP with port 25 open and clean
  reputation. Right for a VPS.
- **`relay`** - the engine authenticates to an SMTP relay (Gmail, SES, your own)
  and hands the mail off. Works from laptops, CI, and serverless where port 25 is
  blocked.
- **`auto`** - try direct first, fall back to the relay. The best default for
  code that runs in both dev and prod. `SendResult.StrategyUsed` tells you which
  path a given message actually took.

Deliverability is a DNS and reputation problem, not a code problem: set up SPF,
DKIM, DMARC, and a matching PTR record for your sending IP. See the
[docs site](https://opensmtp.dev) for the full guide.

---

## Examples

Runnable programs live in [`examples/`](examples), kept parallel to the Python and
Node SDK examples:

| Example | Shows |
| :--- | :--- |
| [`quickstart`](examples/quickstart) | A three-line plain-text send. |
| [`htmlemail`](examples/htmlemail) | HTML with a text fallback via `html/template`. |
| [`relay`](examples/relay) | Sending through an authenticated SMTP relay. |
| [`attachments`](examples/attachments) | A file attachment plus an inline CID image. |
| [`bulkasync`](examples/bulkasync) | Batch send, poll jobs, handle bounces and suppression. |
| [`httpmiddleware`](examples/httpmiddleware) | Sending from inside an `http.HandlerFunc`. |

---

## Pre-fetching the engine

To download and cache the engine binary ahead of time (for example, during a
container build), call:

```go
path, err := opensmtp.Download(context.Background())
```

The download is verified against the release's SHA-256 checksums before it is
installed into your user cache directory.

---

## Related

- **Engine:** [`github.com/opensmtp/core`](https://github.com/opensmtp/core)
- **Python SDK:** `opensmtp` on PyPI
- **Node SDK:** `opensmtp` on npm
- **Docs:** [opensmtp.dev](https://opensmtp.dev)

---

## License

MIT © 2026 Levi Chinecherem. See [LICENSE](LICENSE).
