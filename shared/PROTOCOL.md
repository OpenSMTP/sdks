# OpenSMTP Local Protocol

**Version:** `1`  /  **Status:** Stable  /  **Transport:** HTTP over loopback only

This document is the contract between the OpenSMTP core binary and every SDK. The Go,
Python, and Node SDKs are independent implementations of this one specification - if they
disagree, this file is right and the SDK is wrong.

Changes here are breaking changes. Bump the version prefix (`/v1/` → `/v2/`) rather than
altering an existing field's meaning.

---

## 1. Process lifecycle

The SDK spawns the binary as a child process and reads its stdout until the handshake
completes. The binary writes exactly two handshake lines, in this order, each terminated
by `\n`:

```
READY_ON_PORT:54321
READY_TOKEN:8f14e45fceea167a5a36dedd4bea2543a1b2c3d4e5f60718293a4b5c6d7e8f90
```

- `READY_ON_PORT` - the TCP port the HTTP server bound to. When `OPENSMTP_PORT` is unset
  or `0`, the kernel assigns a free port and this is how the SDK learns it.
- `READY_TOKEN` - a 256-bit hex bearer token, freshly generated each boot. Every request
  to the API must carry it (§3).

After the handshake, stdout carries only structured log lines (§7). An SDK that reads
stdout for the handshake must keep draining it afterwards, or the pipe buffer will fill
and deadlock the binary.

**Shutdown.** The SDK sends `SIGTERM` (or closes stdin, which the binary also treats as a
shutdown signal - this is the portable path on Windows). The binary stops accepting new
requests, finishes in-flight sends, and exits within `OPENSMTP_SHUTDOWN_TIMEOUT`
(default 10s), then exits non-zero if it had to abandon work.

**Crash.** If the binary exits before the handshake, the SDK must surface the binary's
stderr in the raised error. A silent "connection refused" here is the single worst
debugging experience this system can produce; do not let it happen.

---

## 2. Binding

The server binds `127.0.0.1` by default and **must never default to `0.0.0.0`**. A mail
engine reachable from the LAN with a token an attacker can't see is still a port scan and
a CVE away from being an open relay.

`OPENSMTP_HOST` may override this for the Docker sidecar case, where the container
boundary is the security perimeter. When the bind address is not loopback, the binary logs
a warning at startup and refuses to start unless `OPENSMTP_AUTH_TOKEN` was explicitly set
- an unprotected non-loopback bind is never accidental-safe.

---

## 3. Authentication

Every request carries the handshake token:

```
Authorization: Bearer <READY_TOKEN value>
```

A missing or wrong token gets `401` with an `AUTH_REQUIRED` error body. Token comparison
is constant-time.

`OPENSMTP_AUTH_TOKEN` overrides the generated token, which is how the Docker sidecar
works: the app and the container share a secret out of band, since there is no stdout pipe
between them.

**Why a token at all**, when the port is on loopback: any local process - including a web
page in the user's browser, via DNS rebinding - can reach a loopback port. Without a
token, "localhost only" means "any code on this machine can send mail as your domain,
signed with your DKIM key." The token turns local reachability into local authorization.

The binary also requires `Content-Type: application/json` on request bodies and rejects
any request carrying an `Origin` header, which blocks the browser-based attack surface
outright.

---

## 4. Endpoints

| Method | Path | Purpose |
| :--- | :--- | :--- |
| `POST` | `/v1/send` | Build and send a message (sync, or `async` to spool) |
| `POST` | `/v1/send/batch` | Accept an array of messages, spooled and returned as job ids |
| `POST` | `/v1/render` | Build the MIME message and return it **without sending** |
| `GET` | `/v1/jobs` | List spooled/in-flight jobs, `?status=` filterable |
| `GET` | `/v1/jobs/{id}` | Job state, attempts, result/error |
| `DELETE` | `/v1/jobs/{id}` | Cancel a job not yet handed to a remote server |
| `GET` | `/v1/suppression` | The local hard-bounce suppression list |
| `GET` | `/v1/health` | Liveness + readiness, no auth required |
| `GET` | `/v1/version` | Build metadata, no auth required |
| `GET` | `/v1/metrics` | Prometheus text exposition, when enabled |

`/v1/health` and `/v1/version` skip auth so container orchestrators can probe them. They
disclose nothing sensitive - no config values, no keys, no addresses.

### 4.1 `POST /v1/send`

Request body:

```jsonc
{
  // Envelope - required
  "from": "noreply@mycompany.com",       // RFC 5322 addr-spec, no display name
  "to": ["customer@gmail.com"],          // 1+ recipients

  // Envelope - optional
  "from_name": "My Company",             // display name, encoded per RFC 2047 if non-ASCII
  "cc": ["manager@mycompany.com"],
  "bcc": ["archive@mycompany.com"],      // stripped from headers, kept in RCPT TO
  "reply_to": "support@mycompany.com",
  "return_path": "bounces@mycompany.com", // envelope sender; defaults to `from`

  // Content - at least one body required
  "subject": "Welcome to Our Service",
  "text_body": "Welcome! Please verify your email.",
  "html_body": "<html><body><h1>Welcome!</h1></body></html>",

  // Extras - all optional
  "headers": { "List-Unsubscribe": "<https://x.com/u/abc>" },
  "attachments": [
    {
      "filename": "invoice.pdf",
      "content_type": "application/pdf",  // sniffed from filename when omitted
      "content": "<base64>"               // inline bytes, OR:
      // "path": "/var/exports/invoice.pdf"  // stream from disk, never buffered (§16)
    }
  ],
  "inline_images": [
    {
      "cid": "logo",                      // reference as <img src="cid:logo">
      "filename": "logo.png",
      "content_type": "image/png",
      "content": "<base64>"
    }
  ],

  // Per-request overrides of the daemon's configuration
  "strategy": "auto",                     // direct | relay | auto
  "idempotency_key": "order-1234-receipt",

  // Delivery mode and deliverability features (all optional, see §12-17)
  "async": false,                         // 202 + job_id instead of blocking
  "skip_suppression": false,              // send even if the address hard-bounced before
  "unsubscribe": {                        // RFC 8058 one-click, required for bulk to Gmail/Yahoo
    "url": "https://mycompany.com/u/abc123",
    "mailto": "unsub@mycompany.com"
  },
  "tracking": {                           // off unless present AND base_url set; self-hosted only
    "opens": true, "clicks": true,
    "base_url": "https://track.mycompany.com"
  }
}
```

Success - `200`:

```json
{
  "ok": true,
  "message_id": "<20260716T093000.abc123@mycompany.com>",
  "strategy_used": "direct",
  "accepted": ["customer@gmail.com"],
  "mx_host": "gmail-smtp-in.l.google.com",
  "attempts": 1,
  "duration_ms": 842,
  "dkim_signed": true,
  "tls": { "used": true, "version": "TLS1.3", "verified": true }
}
```

`strategy_used` matters: under `auto` it tells the caller whether the message went out
direct or fell back to the relay. Callers who care about cost or provenance need this, and
it cannot be inferred from anything else in the response.

Failure - `4xx`/`5xx`, per §5.

### 4.2 `POST /v1/render`

Identical request body to `/v1/send`. Performs full validation and MIME construction, then
returns the assembled message instead of connecting to anything:

```json
{
  "ok": true,
  "message_id": "<...>",
  "size_bytes": 4211,
  "mime": "MIME-Version: 1.0\r\nFrom: ..."
}
```

Nothing leaves the machine. This is how a user unit-tests their templates and how
`opensmtp doctor` validates a payload in CI. `dkim_signed` is reported but the signature
is computed over the real message, so a rendered message is byte-identical to what would
have been sent.

### 4.3 `GET /v1/health`

```json
{ "ok": true, "status": "ready", "uptime_s": 41, "in_flight": 0, "version": "1.0.0" }
```

`status` is `ready` normally and `draining` after a shutdown signal, which lets a
Kubernetes readiness probe pull the sidecar out of rotation before it dies.

### 4.4 `GET /v1/version`

```json
{ "version": "1.0.0", "commit": "a1b2c3d", "built_at": "2026-07-16T09:00:00Z", "go": "go1.26.5", "os": "linux", "arch": "amd64" }
```

---

## 5. Errors

Every error response shares one shape. SDKs map `code` onto a native exception type; they
must never parse `message`, which is human-facing and may change.

```json
{
  "ok": false,
  "error": {
    "code": "SMTP_PERMANENT",
    "message": "550 5.1.1 The email account that you tried to reach does not exist",
    "retryable": false,
    "smtp_code": 550,
    "smtp_enhanced": "5.1.1",
    "recipient": "typo@gmail.com",
    "attempts": 1
  }
}
```

| `code` | HTTP | Retryable | Meaning |
| :--- | :--- | :--- | :--- |
| `VALIDATION_ERROR` | 400 | no | Malformed payload - bad address, both bodies empty, oversize |
| `AUTH_REQUIRED` | 401 | no | Missing/invalid bearer token |
| `DNS_ERROR` | 502 | yes | MX lookup failed or returned no usable host |
| `CONNECTION_ERROR` | 502 | yes | TCP connect failed or timed out - classic blocked port 25 |
| `TLS_ERROR` | 502 | no | STARTTLS negotiation or certificate verification failed |
| `RELAY_AUTH_ERROR` | 502 | no | Relay rejected the credentials |
| `SMTP_TEMPORARY` | 502 | yes | Recipient returned 4xx after exhausting retries |
| `SMTP_PERMANENT` | 502 | no | Recipient returned 5xx - mailbox gone, blocked, rejected |
| `DKIM_ERROR` | 500 | no | Key unreadable or unusable |
| `RATE_LIMITED` | 429 | yes | Local rate limiter shed the request |
| `SUPPRESSED` | 409 | no | Recipient is on the local hard-bounce suppression list (§14.1) |
| `TIMEOUT` | 504 | yes | Whole operation exceeded `OPENSMTP_TIMEOUT` |
| `INTERNAL` | 500 | no | Bug - should never surface |

`retryable` is the field callers should branch on. The temporary/permanent split is the
only distinction that matters for whether re-sending can possibly help, and getting it
from the transport rather than from regex over an error string is the entire point of
having a typed protocol.

### 5.1 Partial delivery

When some recipients are accepted and others rejected, the send returns `207` with
`ok: false`, both lists populated, and per-recipient errors. Reporting this as a flat
success would silently lose mail; reporting it as a flat failure would cause duplicate
sends on retry.

```json
{
  "ok": false,
  "code": "PARTIAL_DELIVERY",
  "accepted": ["good@gmail.com"],
  "rejected": [{ "recipient": "bad@gmail.com", "smtp_code": 550, "message": "..." }]
}
```

---

## 6. Configuration

Precedence, highest first: **request body field** → **environment variable** → **JSON config
file** (`OPENSMTP_CONFIG`, else `./opensmtp.json`) → **built-in default**.

| Variable | Default | Meaning |
| :--- | :--- | :--- |
| `OPENSMTP_STRATEGY` | `auto` | `direct` / `relay` / `auto` |
| `OPENSMTP_HOST` | `127.0.0.1` | HTTP bind address |
| `OPENSMTP_PORT` | `0` | HTTP bind port; `0` = kernel-assigned |
| `OPENSMTP_AUTH_TOKEN` | *generated* | Override the handshake token |
| `OPENSMTP_RELAY_HOST` | - | Relay hostname |
| `OPENSMTP_RELAY_PORT` | `587` | Relay port |
| `OPENSMTP_RELAY_USERNAME` | - | Relay SMTP AUTH user |
| `OPENSMTP_RELAY_PASSWORD` | - | Relay SMTP AUTH password |
| `OPENSMTP_RELAY_TLS` | `starttls` | `starttls` / `tls` (implicit, port 465) / `none` |
| `OPENSMTP_DKIM_PRIVATE_KEY` | - | Path to PEM private key |
| `OPENSMTP_DKIM_PRIVATE_KEY_PEM` | - | Inline PEM, for secret managers with no filesystem |
| `OPENSMTP_DKIM_DOMAIN` | *from* `from` | `d=` tag |
| `OPENSMTP_DKIM_SELECTOR` | `default` | `s=` tag |
| `OPENSMTP_HELO_HOST` | *system hostname* | EHLO name - must match PTR for direct mode to be trusted |
| `OPENSMTP_TLS_POLICY` | `opportunistic` | `opportunistic` / `required` |
| `OPENSMTP_TLS_INSECURE_SKIP_VERIFY` | `false` | Testing only; logs a loud warning |
| `OPENSMTP_CONCURRENCY` | `8` | Parallel in-flight sends across distinct domains |
| `OPENSMTP_RATE_ADAPTIVE` | `true` | Learn per-domain limits from 4xx/421 feedback |
| `OPENSMTP_RATE_LIMIT_MS` | `0` | Hard floor on the gap between sends; `0` = adaptive only |
| `OPENSMTP_MAX_RETRIES` | `3` | Attempts on a retryable failure |
| `OPENSMTP_RETRY_BACKOFF_MS` | `300000` | Base backoff, doubling per attempt |
| `OPENSMTP_TIMEOUT_MS` | `30000` | Per-send deadline |
| `OPENSMTP_SHUTDOWN_TIMEOUT_MS` | `10000` | Drain window on SIGTERM |
| `OPENSMTP_MAX_MESSAGE_SIZE` | `26214400` | Reject payloads over 25 MiB |
| `OPENSMTP_QUEUE_MODE` | `disk` | `disk` (durable spool) / `memory` (ephemeral) |
| `OPENSMTP_QUEUE_DIR` | `./.opensmtp/queue` | Spool location when `QUEUE_MODE=disk` |
| `OPENSMTP_WEBHOOK_URL` | - | POST delivery/bounce events here |
| `OPENSMTP_WEBHOOK_SECRET` | - | HMAC-SHA256 signs the webhook body |
| `OPENSMTP_LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error` |
| `OPENSMTP_LOG_FORMAT` | `json` | `json` / `text` |
| `OPENSMTP_METRICS` | `false` | Enable `/v1/metrics` |

`OPENSMTP_CONCURRENCY` defaults to `8` and parallelism is scoped **per destination domain**:
eight workers may run, but two messages to the same domain still serialize behind that
domain's rate limiter (§13). This is what makes concurrency safe to enable by default -
the thing that gets an IP throttled is hammering one provider, not sending to eight
different ones at once.

---

## 7. Logging

Structured JSON to stdout, one object per line, after the handshake lines.

```json
{"level":"info","ts":"2026-07-16T09:30:00Z","event":"send.ok","message_id":"<...>","strategy":"direct","mx":"gmail-smtp-in.l.google.com","duration_ms":842,"attempts":1}
```

**Bodies, subjects, attachments, and DKIM keys are never logged at any level.** Recipient
addresses appear only at `debug`. The privacy claim in the blueprint - "OpenSMTP does not
have logging that saves email bodies" - is enforced here or it is not true anywhere.

---

## 8. Validation rules

The binary enforces these before any network activity. SDKs may pre-validate for a faster
error, but must not rely on it - the binary is the authority.

1. `from` and every recipient must parse as RFC 5322 `addr-spec`.
2. **Header injection**: any `\r` or `\n` in `subject`, `from_name`, an address, or a
   custom header value is rejected outright, never sanitized-and-continued. This is how
   attacker-controlled input turns one email into a spam relay by injecting `Bcc:` lines,
   and silently stripping the newline would leave the caller believing their input was
   safe.
3. Custom `headers` may not override headers the binary owns: `From`, `To`, `Cc`,
   `Bcc`, `Subject`, `Date`, `Message-ID`, `MIME-Version`, `Content-Type`,
   `Content-Transfer-Encoding`, `DKIM-Signature`.
4. At least one of `text_body` / `html_body` must be non-empty.
5. Total assembled size must not exceed `OPENSMTP_MAX_MESSAGE_SIZE`.
6. `attachments[].content` and `inline_images[].content` must be valid base64.
7. Every `inline_images[].cid` must be unique.

---

## 9. MIME construction

The structure the binary emits, chosen by what the payload contains:

| Payload | Structure |
| :--- | :--- |
| text only | `text/plain` |
| html only | `multipart/alternative` (text part auto-derived from HTML) |
| text + html | `multipart/alternative` |
| \+ inline images | `multipart/related` wrapping the `alternative` |
| \+ attachments | `multipart/mixed` wrapping the above |

Always-present headers: `From`, `To`, `Subject`, `Date`, `Message-ID`, `MIME-Version`.
`Message-ID` is generated as `<timestamp.random@from-domain>` when the caller does not
supply one. These are not optional garnish - a message without `Date` and `Message-ID` is
treated as spam by essentially every major provider, and the blueprint's payload example
omits them because it is illustrating the *API*, not the wire format.

When only `html_body` is given, the binary derives a plain-text part rather than sending
HTML alone. The blueprint calls the text fallback "highly recommended"; deriving it makes
the recommended path the default one, and a caller who supplies `text_body` always wins.

Encoding is quoted-printable for text parts, base64 for binary. Headers with non-ASCII are
RFC 2047 encoded. Line endings are CRLF throughout.

---

## 10. Idempotency

`idempotency_key` is recorded in the durable spool (§12) with a 24-hour TTL. A repeat send
with a key already seen returns the original result and `"idempotent_replay": true`
instead of sending again. Because the record lives on disk alongside the queue, the
guarantee survives a crash and a restart - a retry loop that fires again after the process
comes back will not double-send.

Under `OPENSMTP_QUEUE_MODE=memory` the key set is in-memory and dies with the process.

---

## 12. Durable queue

Accepting a message means taking responsibility for it. The spool at `OPENSMTP_QUEUE_DIR`
makes that responsibility real: a message is written and `fsync`'d **before** `/v1/send`
returns, so a crash mid-retry loses nothing. On restart the binary scans the spool and
resumes in-flight work.

**On-disk format.** One file per message, `<ulid>.msg`, containing a JSON envelope header
followed by the raw MIME bytes. ULID names sort lexically by creation time, so recovery is
an ordered directory walk with no index to corrupt. Writes are atomic: write to
`<ulid>.tmp`, fsync, rename - rename being atomic on POSIX and on Windows via
`MoveFileEx`. State transitions are separate marker files (`<ulid>.sending`, `<ulid>.done`)
so a torn write can never leave a message in an ambiguous state; anything with no marker
on startup is simply requeued.

**Delivery semantics: at-least-once.** A crash in the window between the remote server's
`250 OK` and our `.done` marker will redeliver on restart. Exactly-once is not achievable
over SMTP - the protocol has no way to ask "did you already take this?" - so the honest
statement is at-least-once, plus `Message-ID` stability across retries so recipient servers
can dedupe on their side, plus the idempotency key for the caller's own retries. Do not
claim more than this anywhere in the docs.

**Modes.** `disk` is the default. `memory` restores fully-ephemeral behavior for people who
genuinely want it - CI runs, read-only filesystems, throwaway containers - and is the
right choice when the caller has its own durable outbox and would rather own delivery
state itself.

### 12.1 Async send

`POST /v1/send` with `"async": true` returns `202` as soon as the message is spooled:

```json
{ "ok": true, "job_id": "01J2ZQ8F3K5P7M9R", "status": "queued", "message_id": "<...>" }
```

`GET /v1/jobs/{job_id}` returns current state - one of `queued`, `sending`, `sent`,
`failed`, `deferred`, or `cancelled` - with `attempts`, `next_attempt_at`, and the final
result or error once terminal:

```json
{
  "job_id": "01J2ZQ8F3K5P7M9R",
  "message_id": "<...@mycompany.com>",
  "status": "sent",
  "attempts": 1,
  "created_at": "2026-07-16T09:30:00Z",
  "next_attempt_at": "2026-07-16T09:35:00Z",
  "response": { },
  "error": { }
}
```

`GET /v1/jobs` lists jobs with optional `?status=` filtering. `POST /v1/send/batch` accepts
`{ "messages": [ ... ] }` and spools each. Both return the same envelope - an `ok` flag and
a `jobs` array of the summary form (`job_id`, `message_id`, `status`):

```json
{ "ok": true, "jobs": [ { "job_id": "01J2Z...", "message_id": "<...>", "status": "queued" } ] }
```

`DELETE /v1/jobs/{job_id}` cancels anything not yet handed to a remote server, moving it to
`cancelled`.

Synchronous send (the default) still blocks until delivery resolves - it is the simplest
thing to reason about and most callers should keep it. Async exists for bulk, where
holding an HTTP connection open per message is absurd.

---

## 13. Adaptive rate limiting

Every destination domain gets its own token bucket, and the bucket **learns**. It starts
optimistic, and any `421`, `450`, `451`, or a `4xx` mentioning rate/throttle/too many
halves that domain's rate and schedules a backoff; sustained success walks it back up
(additive-increase/multiplicative-decrease, the same shape as TCP congestion control).

Known provider limits (Gmail, Outlook, Yahoo, Apple) ship as conservative starting buckets
so the first send to a big provider does not have to learn the limit the hard way - by
getting throttled.

`OPENSMTP_RATE_LIMIT_MS` still exists as a hard floor and composes with the adaptive
limiter; the stricter of the two wins. Set `OPENSMTP_RATE_ADAPTIVE=false` to get exactly
the old fixed-delay behavior.

This is the difference between a tool that sends mail and a tool that keeps your IP
deliverable. A fixed delay a user guessed at is either too slow (wasting hours) or too
fast (burning the reputation the whole project depends on). The server tells you its
limits in its 4xx responses; listening is free.

---

## 14. Delivery events and bounce classification

Every terminal outcome emits an event, delivered three ways: the structured log, the
optional webhook, and `/v1/jobs/{id}`.

```jsonc
{
  "event": "bounce",            // queued|sending|delivered|deferred|bounce|failed
  "job_id": "01J2ZQ8F3K5P7M9R",
  "message_id": "<...@mycompany.com>",
  "recipient": "typo@gmail.com",
  "ts": "2026-07-16T09:30:00Z",
  "bounce": {
    "type": "hard",             // hard | soft | block
    "reason": "mailbox_not_found",
    "smtp_code": 550,
    "smtp_enhanced": "5.1.1",
    "diagnostic": "550 5.1.1 The email account that you tried to reach does not exist"
  }
}
```

`reason` is a stable enum - `mailbox_not_found`, `mailbox_full`, `domain_not_found`,
`policy_rejected`, `spam_content`, `spam_reputation`, `rate_limited`, `greylisted`,
`relay_denied`, `tls_required`, `message_too_large`, `unknown` - parsed from SMTP codes and
enhanced status codes.

The classification is the payload. "Your send failed, here is a 550" is not actionable;
"this address does not exist, stop mailing it" and "your IP's reputation is the problem"
lead to opposite responses, and telling them apart is exactly the work a user should not
have to redo with regexes. A **hard bounce means suppress the address permanently** - the
single most important signal in email deliverability, since repeatedly mailing dead
addresses is what convinces Gmail you are a spammer.

Webhooks are signed: `X-OpenSMTP-Signature: sha256=<hex>` is an HMAC of the raw body under
`OPENSMTP_WEBHOOK_SECRET`, with delivery retried on 5xx with backoff.

### 14.1 Suppression list

Hard bounces are written to a local suppression list at `<queue_dir>/suppression.json`, and
subsequent sends to a suppressed address fail fast with `SUPPRESSED` (`retryable: false`)
without touching the network. `"skip_suppression": true` on a request overrides it;
`opensmtp suppress list|add|remove` manages it.

`GET /v1/suppression` returns the list as `{ "ok": true, "entries": [ ... ] }`, each entry
carrying the address, the reason it was suppressed, and when.

This stays local and self-hosted. It never phones home, which keeps it consistent with the
project's sovereignty stance while giving users the one piece of list hygiene that
materially protects their IP.

---

## 15. Open and click tracking - off by default

Tracking is supported, **disabled by default**, and entirely self-hosted:

```jsonc
"tracking": {
  "opens": true,
  "clicks": true,
  "base_url": "https://track.mycompany.com"   // the user's own endpoint, required
}
```

With `opens`, a 1x1 pixel pointing at `base_url` is appended to the HTML part. With
`clicks`, `<a href>` targets are rewritten through `base_url`. The binary only rewrites the
markup - **it never receives, proxies, or stores a single tracking hit.** Those go to
infrastructure the user runs, on a domain the user owns.

This is the one feature in this document that cuts against the blueprint's privacy stance,
so it is drawn narrowly on purpose. The blueprint's objection ("we never proxy or intercept
your email traffic") is preserved exactly: no OpenSMTP-operated endpoint exists to proxy
anything through. What was actually being refused was *surveillance by the vendor*, and
there is no vendor here. A user who wants to know whether their password-reset mail got
opened should not have to abandon the tool to find out - but they must opt in, and they
must own the endpoint. `base_url` has no default and tracking silently no-ops without it.

Rewritten links keep their original target in a signed, opaque parameter, so a user who
tears the tracking endpoint down does not leave dead links in mail already delivered.

---

## 16. Streaming attachments

Attachments accept either inline base64 (`content`) or a local file reference:

```jsonc
"attachments": [
  { "filename": "report.pdf", "path": "/var/exports/report.pdf" }
]
```

With `path`, the binary streams the file through a base64 encoder straight onto the wire
and never holds it in memory - so the ceiling is `OPENSMTP_MAX_MESSAGE_SIZE` (default
25 MiB, matching what real recipient servers accept) rather than available RAM. `path` is
resolved relative to the binary's working directory and is rejected if it escapes
`OPENSMTP_ATTACHMENT_ROOT` when that is set, which matters the moment a filename reaches
this field from user input.

`content` remains the right choice for SDK ergonomics and the Docker sidecar, where the
caller's filesystem is not the binary's.

---

## 17. One-click unsubscribe

```jsonc
"unsubscribe": { "url": "https://mycompany.com/u/abc123", "mailto": "unsub@mycompany.com" }
```

emits both `List-Unsubscribe` and `List-Unsubscribe-Post: List-Unsubscribe=One-Click` per
RFC 8058.

This is not list management, which stays the caller's job. It is a header pair that Gmail
and Yahoo have **required** of bulk senders since February 2024 - without it, bulk mail to
either provider is rejected or spam-foldered on arrival. Hand-rolling it via the `headers`
map is easy to get subtly wrong (the `-Post` header is the half everyone forgets), and the
blueprint's decision to skip it predates the rule change.

---

## 18. Reference schemas

`send-request.schema.json`, `send-response.schema.json`, and `error.schema.json` in this
directory are the machine-readable form of §4 and §5. SDK test suites validate their
serialized payloads against them, which is what keeps three independent implementations
honest.
