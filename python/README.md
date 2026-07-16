<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/OpenSMTP/.github/main/assets/logo-wordmark-ondark.png">
  <img alt="OpenSMTP" src="https://raw.githubusercontent.com/OpenSMTP/.github/main/assets/logo-wordmark-onlight.png" width="360">
</picture>

# OpenSMTP for Python

**A self-hosted mail delivery engine for developers who want the reliability of modern email infrastructure without relying on third-party email platforms - now in Python.**

[![PyPI version](https://img.shields.io/pypi/v/opensmtp.svg)](https://pypi.org/project/opensmtp/)
[![Python versions](https://img.shields.io/pypi/pyversions/opensmtp.svg)](https://pypi.org/project/opensmtp/)
[![Downloads](https://img.shields.io/pypi/dm/opensmtp.svg)](https://pypi.org/project/opensmtp/)
[![CI](https://img.shields.io/github/actions/workflow/status/OpenSMTP/sdks/ci.yml?branch=main&label=CI)](https://github.com/OpenSMTP/sdks/actions)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Typed: mypy strict](https://img.shields.io/badge/mypy-strict-blue.svg)](https://mypy.readthedocs.io/)
[![Code style: ruff](https://img.shields.io/badge/style-ruff-000000.svg)](https://github.com/astral-sh/ruff)
[![Zero dependencies](https://img.shields.io/badge/runtime%20deps-0-success.svg)](pyproject.toml)

</div>

---

## What it is

OpenSMTP is a small, portable mail engine you bundle *inside* your application instead of
renting from a cloud email API. Your code talks to a local engine over loopback HTTP; the
engine speaks raw SMTP to the world - MX lookups, TLS, DKIM signing, retries, MIME
construction, all handled for you.

- **No monthly bill, no vendor lock-in, no rate-limited API key.** You provide the road
  (your IP, your DNS), the engine drives on it.
- **Zero runtime dependencies.** The Python package is pure standard library. `pip install
  opensmtp` pulls in nothing else.
- **Fully typed**, ships a `py.typed` marker, passes `mypy --strict`.
- **Three lines to send an email**, and no template language forced on you - you own the
  HTML.

> OpenSMTP is the car; DNS and PTR are the roads. It handles the protocol and MIME; you
> handle your domain's reputation. See [Deliverability](#relay-vs-direct-which-mode).

---

## Install

```bash
pip install opensmtp
```

The engine binary is resolved automatically on first use. To pre-fetch it in a Docker or
CI build (so the first run makes no network call):

```bash
python -m opensmtp download
```

Resolution order: the `OPENSMTP_BINARY` environment variable → a binary bundled in the
wheel → a checksum-verified download from the engine's GitHub releases into a per-user
cache.

---

## Quickstart

```python
from opensmtp import OpenSMTP

with OpenSMTP(default_from="noreply@mycompany.com") as mail:
    mail.send(
        to="customer@gmail.com",
        subject="Welcome",
        text_body="Thanks for signing up.",
    )
```

That is the whole thing. Constructing `OpenSMTP()` spawns the engine and completes its
handshake; the `with` block shuts it down cleanly when you are done.

Here is what happens on the wire when that runs in direct mode:

```text
   your code --HTTP--> local engine --SMTP--> gmail-smtp-in.l.google.com
                                       |
   ← 220 gmail-smtp-in.l.google.com ESMTP
   → EHLO mail.mycompany.com
   ← 250-STARTTLS
   → STARTTLS
   ← 220 2.0.0 Ready to start TLS
   → MAIL FROM:<noreply@mycompany.com>
   → RCPT TO:<customer@gmail.com>
   → DATA ... (MIME with DKIM-Signature) ...
   ← 250 2.0.0 OK  1706... - gsmtp
```

---

## The API surface

```python
OpenSMTP(
    *,
    default_from=None, default_from_name=None,   # SDK-side sender defaults
    strategy=None,                               # "direct" | "relay" | "auto"
    relay_host=None, relay_port=None,
    relay_username=None, relay_password=None, relay_tls=None,
    dkim_private_key=None, dkim_private_key_pem=None,
    dkim_domain=None, dkim_selector=None,
    helo_host=None, tls_policy=None, tls_insecure_skip_verify=None,
    concurrency=None, rate_adaptive=None, rate_limit_ms=None,
    max_retries=None, retry_backoff_ms=None, timeout_ms=None,
    queue_mode=None, queue_dir=None,
    webhook_url=None, webhook_secret=None,
    log_level=None, log_format=None, metrics=None,
    binary_path=None, env=None, autostart=True,
)
```

Every configuration keyword maps to an `OPENSMTP_*` environment variable the engine reads;
anything you do not pass falls through to the environment and then to the engine's
defaults.

| Method | Returns | Purpose |
| :--- | :--- | :--- |
| `send(to, subject, *, text_body, html_body, ...)` | `SendResult` | Build and send, blocking until it resolves |
| `send_async(to, subject, ...)` | `Job` | Spool the message, return immediately |
| `send_batch([{...}, ...])` | `list[Job]` | Spool an array of messages |
| `render(to, subject, ...)` | `RenderResult` | Build the MIME and return it **without sending** |
| `job(job_id)` | `Job` | Fetch one job's current state |
| `jobs(status=None)` | `list[Job]` | List spooled/in-flight jobs |
| `cancel(job_id)` | `bool` | Cancel a job not yet handed off |
| `suppression()` | `list[SuppressionEntry]` | The local hard-bounce suppression list |
| `health()` | `dict` | Engine liveness/readiness |
| `version()` | `dict` | Engine build metadata |

`send()` keyword arguments:

| Argument | Type | Notes |
| :--- | :--- | :--- |
| `to` | `str \| list[str]` | One or many recipients |
| `subject` | `str` | |
| `text_body` / `html_body` | `str` | At least one required; HTML-only auto-derives a text part |
| `from_` / `from_name` | `str` | Overrides the client's `default_from` |
| `cc` / `bcc` | `str \| list[str]` | |
| `reply_to` / `return_path` | `str` | |
| `headers` | `dict[str, str]` | Custom headers; the engine rejects ones it owns |
| `attachments` | see below | Paths, `(filename, bytes)`, or `Attachment` models |
| `inline_images` | see below | `InlineImage` models or `(cid, path)` |
| `strategy` | `str` | Per-message override of the send strategy |
| `idempotency_key` | `str` | Repeat sends with the same key return the original result |
| `unsubscribe` | `Unsubscribe \| dict` | Emits RFC 8058 one-click headers |
| `tracking` | `Tracking \| dict` | Self-hosted open/click tracking |
| `skip_suppression` | `bool` | Send even to a previously hard-bounced address |

`SendResult` exposes `ok`, `message_id`, `strategy_used`, `accepted`, `mx_host`,
`attempts`, `duration_ms`, `dkim_signed`, `tls` (`.used/.version/.verified`), and
`idempotent_replay`. The raw response is always on `.raw`.

---

## HTML email

You build the markup with whatever you like - an f-string, Jinja, a rendered component -
and pass the final string. Always include a `text_body` fallback.

```python
name, link = "Ada", "https://mycompany.com/verify/abc123"

with OpenSMTP(default_from="noreply@mycompany.com", default_from_name="My Company") as mail:
    mail.send(
        to="ada@example.com",
        subject="Welcome to My Company",
        text_body=f"Hi {name}, verify your email: {link}",
        html_body=f"""\
<!doctype html>
<html><body style="font-family: system-ui, sans-serif;">
  <h1 style="color:#2563eb;">Welcome, {name}!</h1>
  <p><a href="{link}">Verify email</a></p>
</body></html>""",
    )
```

## Attachments and inline images

```python
from pathlib import Path
from opensmtp import Attachment, InlineImage, OpenSMTP

with OpenSMTP(default_from="billing@mycompany.com") as mail:
    mail.send(
        to="customer@example.com",
        subject="Invoice #1042",
        html_body='<img src="cid:logo"><h2>Your invoice is attached</h2>',
        text_body="Your invoice is attached.",
        attachments=[
            "exports/invoice-1042.pdf",                                   # a path
            ("terms.pdf", Path("legal/terms.pdf").read_bytes()),          # (name, bytes)
            Attachment(filename="notes.txt", content=b"thanks!"),         # a model
        ],
        inline_images=[
            InlineImage(cid="logo", filename="logo.png",
                        content=Path("assets/logo.png").read_bytes()),
        ],
    )
```

Paths and bytes are base64-encoded by the SDK, so the engine never needs access to your
filesystem - the right behaviour for the Docker sidecar deployment too.

## Async and bulk sending

For volume, spool and poll instead of holding a connection open per message:

```python
with OpenSMTP(default_from="news@mycompany.com", queue_mode="disk") as mail:
    jobs = mail.send_batch([
        {"to": a, "subject": "Update", "html_body": f"<p>Hi {a}</p>",
         "unsubscribe": {"url": f"https://mycompany.com/u/{a}"}}
        for a in ["alice@example.com", "bob@example.com"]
    ])

    for job in jobs:
        job.wait(timeout=120)            # poll until terminal
        print(job.job_id, job.status)

    for entry in mail.suppression():     # hard bounces are recorded automatically
        print("suppressed:", entry.recipient, entry.reason)
```

A single async send returns a `Job` you can `reload()`, `wait(...)`, or `cancel()`.

---

## Error handling

Every failure raises a typed subclass of `OpenSMTPError`. **Branch on the exception type
or on `.retryable` - never parse `.message`**, which is human-facing and may change.

```python
from opensmtp import OpenSMTP, OpenSMTPError, SuppressedError

with OpenSMTP(default_from="noreply@mycompany.com") as mail:
    try:
        mail.send(to="typo@gmial.com", subject="Hi", text_body="...")
    except SuppressedError as exc:
        print("already bounced, skipping:", exc.recipient)
    except OpenSMTPError as exc:
        if exc.retryable:
            schedule_retry(exc)          # 4xx, DNS, connection, timeout, rate limit
        else:
            give_up(exc)                 # 5xx, validation, TLS, DKIM, auth
```

| Exception | `code` | Retryable | Meaning |
| :--- | :--- | :---: | :--- |
| `ValidationError` | `VALIDATION_ERROR` | no | Malformed payload - bad address, empty body, oversize |
| `AuthError` | `AUTH_REQUIRED` | no | Missing/invalid local API token |
| `DNSError` | `DNS_ERROR` | yes | MX lookup failed or returned no usable host |
| `ConnectionError` | `CONNECTION_ERROR` | yes | TCP connect failed - classically a blocked port 25 |
| `TLSError` | `TLS_ERROR` | no | STARTTLS or certificate verification failed |
| `RelayAuthError` | `RELAY_AUTH_ERROR` | no | Relay rejected the credentials |
| `SMTPTemporaryError` | `SMTP_TEMPORARY` | yes | Recipient returned 4xx after retries |
| `SMTPPermanentError` | `SMTP_PERMANENT` | no | Recipient returned 5xx - mailbox gone/blocked |
| `DKIMError` | `DKIM_ERROR` | no | DKIM key unreadable or unusable |
| `RateLimitedError` | `RATE_LIMITED` | yes | Local rate limiter shed the request |
| `SuppressedError` | `SUPPRESSED` | no | Recipient is on the local hard-bounce list |
| `TimeoutError` | `TIMEOUT` | yes | Operation exceeded the configured deadline |
| `PartialDeliveryError` | `PARTIAL_DELIVERY` | no | Some recipients accepted, others rejected |
| `InternalError` | `INTERNAL` | no | Engine bug - should never surface |

Every exception carries `.code`, `.retryable`, `.smtp_code`, `.smtp_enhanced`,
`.recipient`, and `.attempts` where they apply. `PartialDeliveryError` additionally carries
`.accepted` and `.rejected` so a retry hits only the addresses that failed.

---

## Django integration

A ready-to-use email backend lives in
[`examples/06_django_integration.py`](examples/06_django_integration.py). Point Django at
it and every `send_mail`, password-reset, and `EmailMultiAlternatives` flows through
OpenSMTP:

```python
# settings.py
EMAIL_BACKEND = "myproject.opensmtp_backend.OpenSMTPBackend"
DEFAULT_FROM_EMAIL = "noreply@mycompany.com"
OPENSMTP_OPTIONS = {"strategy": "relay", "relay_host": "smtp.gmail.com",
                    "relay_username": "you@gmail.com", "relay_password": "app-password"}
```

## Flask (and any framework)

Keep one client for the app's lifetime and send from your views:

```python
from flask import Flask
from opensmtp import OpenSMTP

app = Flask(__name__)
mail = OpenSMTP(default_from="noreply@mycompany.com")   # starts the engine once

@app.post("/signup")
def signup():
    mail.send(to=request.form["email"], subject="Welcome", text_body="Thanks!")
    return {"ok": True}

import atexit
atexit.register(mail.close)                             # stop the engine on shutdown
```

---

## Relay vs direct: which mode?

| | **Direct** | **Relay** | **Auto** |
| :--- | :--- | :--- | :--- |
| Connects to | The recipient's mail server | Your configured SMTP server | Direct, falling back to relay |
| Needs port 25 outbound | Yes | No (587/465) | Prefers 25, tolerates its absence |
| Best for | A VPS with a clean IP and DNS set up | Laptops, CI, serverless, blocked networks | Code that must run in both |

Run **direct** on a commercial VPS with outbound port 25 open, SPF/DKIM/DMARC configured,
and a PTR record that resolves back to your domain. Run **relay** from anywhere port 25 is
blocked - a laptop, a CI runner, AWS Lambda. Choose **auto** when the same code ships to
both. Direct mail from a residential IP will almost always be spam-foldered; that is IP
reputation, not a fault in the engine.

Sending as your own domain? You need the DNS trinity - **SPF**, **DKIM**, **DMARC** - plus
a matching **PTR** record. See [`examples/07_dkim_signed.py`](examples/07_dkim_signed.py).

---

## Examples

Runnable, commented scripts in [`examples/`](examples/):

| File | Shows |
| :--- | :--- |
| [`01_quickstart.py`](examples/01_quickstart.py) | Three-line plain-text send |
| [`02_html_email.py`](examples/02_html_email.py) | HTML + text fallback from a template |
| [`03_relay_mode.py`](examples/03_relay_mode.py) | Sending through a Gmail/SMTP relay |
| [`04_attachments.py`](examples/04_attachments.py) | PDF attachment + inline image via CID |
| [`05_bulk_async.py`](examples/05_bulk_async.py) | Batch send, job polling, suppression |
| [`06_django_integration.py`](examples/06_django_integration.py) | A Django `EmailBackend` |
| [`07_dkim_signed.py`](examples/07_dkim_signed.py) | Domain mail with DKIM |

---

## Command line

```bash
python -m opensmtp download        # pre-fetch the engine into the cache
python -m opensmtp where           # print the resolved engine path
python -m opensmtp version         # print the SDK version
```

---

## Development

```bash
pip install -e ".[dev]"
pytest              # test suite (uses a protocol-speaking stub, no real binary needed)
mypy                # strict type checking
ruff check .        # linting
python -m build     # build the wheel and sdist
```

---

## Links

- **Documentation:** <https://opensmtp.dev/docs>
- **Engine (core):** <https://github.com/OpenSMTP/core>
- **SDK monorepo (Python / Node / Go):** <https://github.com/OpenSMTP/sdks>
- **Issues:** <https://github.com/OpenSMTP/sdks/issues>

## License

MIT © 2026 Levi Chinecherem. See [LICENSE](LICENSE).
