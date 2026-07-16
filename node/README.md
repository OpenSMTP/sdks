<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/OpenSMTP/.github/main/assets/logo-wordmark-ondark.png">
    <img alt="OpenSMTP" src="https://raw.githubusercontent.com/OpenSMTP/.github/main/assets/logo-wordmark-onlight.png" width="360">
  </picture>
</p>

# opensmtp

<p align="center">
  <em>A self-hosted mail delivery engine for Node.js.</em><br />
  The reliability of modern email infrastructure - durable queues, DKIM, retries, bounce handling - without relying on third-party email platforms. Zero runtime dependencies.
</p>

<p align="center">
  <a href="https://www.npmjs.com/package/opensmtp"><img alt="npm version" src="https://img.shields.io/npm/v/opensmtp.svg?logo=npm&color=cb3837" /></a>
  <a href="https://www.npmjs.com/package/opensmtp"><img alt="node versions" src="https://img.shields.io/node/v/opensmtp.svg?logo=node.js&color=339933" /></a>
  <a href="https://www.npmjs.com/package/opensmtp"><img alt="downloads" src="https://img.shields.io/npm/dm/opensmtp.svg?color=blue" /></a>
  <a href="https://bundlephobia.com/package/opensmtp"><img alt="bundle size" src="https://img.shields.io/bundlephobia/minzip/opensmtp.svg?label=min%2Bgzip" /></a>
  <a href="https://github.com/OpenSMTP/sdks/actions"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/OpenSMTP/sdks/ci.yml?branch=main&logo=github&label=CI" /></a>
  <a href="./LICENSE"><img alt="license" src="https://img.shields.io/npm/l/opensmtp.svg?color=success" /></a>
  <img alt="types included" src="https://img.shields.io/npm/types/opensmtp.svg?logo=typescript&color=3178c6" />
  <img alt="ESM + CJS" src="https://img.shields.io/badge/module-ESM%20%2B%20CJS-f7df1e" />
</p>

---

## What it is

For decades, sending email from code has meant a choice between two extremes: raw SMTP (free, but a minefield of MIME, TLS, DKIM, retries, and rate limits) or a cloud API like SendGrid or SES (turnkey, but a recurring bill and a third party in your delivery path).

**OpenSMTP is neither.** It's a small, statically-compiled engine (written in Go) that runs *on your own machine* - your VPS, your CI runner, your container. This package spawns it as a local subprocess, talks to it over loopback, and gives you a clean, typed API. The engine handles MIME construction, MX lookups, STARTTLS, DKIM signing, retries, adaptive per-domain rate limiting, and a durable on-disk queue. You keep your IP, your reputation, and your data.

> **OpenSMTP is the car; DNS and PTR are the roads. You build the roads, we handle the protocol.**

- **Zero runtime dependencies.** Node built-ins only. No `axios`, no `nodemailer`.
- **Radically simple.** Three lines to a sent email.
- **Fully typed.** Every request, response, and error has a TypeScript type. Ships ESM + CJS + `.d.ts`.
- **Private by default.** Bodies, subjects, and keys are never logged. Nothing leaves the machine until the engine opens an SMTP connection to the outside world.

---

## Install

```bash
npm install opensmtp
```

On install, the correct engine binary for your platform is fetched and cached. To skip that (air-gapped installs, custom binaries):

```bash
OPENSMTP_SKIP_DOWNLOAD=1 npm install opensmtp
# fetch it later, on demand:
npx opensmtp download
```

Point at a specific binary any time with the `OPENSMTP_BINARY` environment variable.

**Requirements:** Node.js **18+**. Linux, macOS, or Windows on `x64` / `arm64`.

---

## Quickstart

```ts
import { OpenSMTP } from 'opensmtp';

const mail = new OpenSMTP({ from: 'noreply@mycompany.com' });
await mail.send({ to: 'customer@example.com', subject: 'Hello', htmlBody: '<h1>Hi!</h1>' });
```

That's it. The engine starts lazily on the first `send`, so `new OpenSMTP()` never blocks. Under the hood the SDK spawns the engine, reads its handshake, and speaks the local protocol for you:

```text
  your code           the SDK                 the engine                the internet
  ---------           -------                 ----------                ------------
  mail.send(...)  -->  spawn + handshake  -->  READY_ON_PORT:54321
                       POST /v1/send      -->  build MIME / MX lookup
                                               STARTTLS / DKIM sign  -->  250 2.0.0 OK
                  <--  { ok, messageId }  <--  parse 250
```

Clean up when your script exits - or let `await using` do it for you:

```ts
await using mail = new OpenSMTP({ from: 'noreply@mycompany.com' });
await mail.send({ to: 'customer@example.com', subject: 'Hi', textBody: 'Hello there' });
// engine is torn down automatically at the end of the block
```

On a long-lived server (Next.js, Express, ...) you typically keep one client for the process's lifetime and never call `close()` - the SDK registers exit hooks so the engine never gets orphaned.

---

## API

Construct once, then call any of these. Every method returns a `Promise`.

```ts
const mail = new OpenSMTP(options?: OpenSMTPOptions);
```

| Method | Signature | Purpose |
| :--- | :--- | :--- |
| `send` | `(message: Message) => Promise<SendResult>` | Send and block until delivery resolves. |
| `sendAsync` | `(message: Message) => Promise<Job>` | Spool and return a job immediately. |
| `sendBatch` | `(messages: Message[]) => Promise<Job[]>` | Spool many messages; one job each. |
| `render` | `(message: Message) => Promise<RenderResult>` | Build the MIME message without sending it. |
| `job` | `(id: string) => Promise<Job>` | Current state of a spooled job. |
| `jobs` | `(filter?: JobFilter) => Promise<Job[]>` | List jobs, optionally by `status`. |
| `cancel` | `(id: string) => Promise<Job>` | Cancel a job not yet handed to a remote server. |
| `suppression` | `() => Promise<SuppressionEntry[]>` | Read the local hard-bounce suppression list. |
| `health` | `() => Promise<Health>` | Engine liveness/readiness. |
| `version` | `() => Promise<Version>` | Engine build metadata. |
| `close` | `() => Promise<void>` | Drain in-flight sends, then stop the engine. |

The client also implements `AsyncDisposable`, so `await using mail = new OpenSMTP()` cleans up automatically.

### The `Message` object

```ts
await mail.send({
  from: 'noreply@mycompany.com',   // optional - defaults to the client's `from`
  fromName: 'My Company',          // display name
  to: 'customer@example.com',      // string | string[]
  cc: ['manager@mycompany.com'],
  bcc: 'archive@mycompany.com',
  replyTo: 'support@mycompany.com',
  subject: 'Welcome',
  textBody: 'Plain-text fallback',
  htmlBody: '<h1>Welcome</h1>',
  headers: { 'X-Campaign': 'onboarding' },
  attachments: [
    { filename: 'invoice.pdf', content: pdfBuffer },        // Buffer or base64 string
    { filename: 'big.zip', path: '/var/exports/big.zip' },  // streamed from disk
  ],
  inlineImages: [{ cid: 'logo', filename: 'logo.png', content: logoBuffer }],
  strategy: 'auto',                // 'direct' | 'relay' | 'auto'
  idempotencyKey: 'order-1234',    // repeat sends replay the first result
  unsubscribe: { url: 'https://mycompany.com/u/abc', mailto: 'unsub@mycompany.com' },
  tracking: { opens: true, clicks: true, baseUrl: 'https://track.mycompany.com' },
});
```

Only `to` plus one of `textBody` / `htmlBody` is strictly required. If you supply only `htmlBody`, the engine derives a plain-text part for you - but supplying your own always wins.

### A `SendResult`

```ts
{
  ok: true,
  messageId: '<20260716T093000.abc@mycompany.com>',
  strategyUsed: 'direct',          // 'direct' or 'relay' - matters under `auto`
  accepted: ['customer@example.com'],
  mxHost: 'gmail-smtp-in.l.google.com',
  attempts: 1,
  durationMs: 842,
  dkimSigned: true,
  tls: { used: true, version: 'TLS1.3', verified: true },
}
```

### Client options

Every option below maps to an engine configuration variable. Common ones:

| Option | Type | Notes |
| :--- | :--- | :--- |
| `from` / `fromName` | `string` | Default sender for messages that omit it. |
| `strategy` | `'direct' \| 'relay' \| 'auto'` | Default sending strategy. |
| `relayHost` / `relayPort` | `string` / `number` | Relay endpoint (relay/auto mode). |
| `relayUsername` / `relayPassword` | `string` | Relay SMTP AUTH credentials. |
| `relayTls` | `'starttls' \| 'tls' \| 'none'` | Relay transport security. |
| `dkimPrivateKey` / `dkimPrivateKeyPem` | `string` | DKIM key by path, or inline PEM. |
| `dkimDomain` / `dkimSelector` | `string` | DKIM `d=` and `s=` tags. |
| `timeoutMs` / `maxRetries` / `retryBackoffMs` | `number` | Delivery deadline and retry policy. |
| `queueMode` / `queueDir` | `'disk' \| 'memory'` / `string` | Durable spool vs. ephemeral. |
| `binaryPath` | `string` | Use a specific engine binary. |
| `debug` | `boolean \| Logger` | Surface engine log lines. |
| `env` | `Record<string, string>` | Extra environment variables for the engine. |

See the full list in the exported `OpenSMTPOptions` type - it covers concurrency, adaptive rate limiting, TLS policy, HELO host, webhooks, metrics, and more.

---

## Error handling

Every failure is a typed exception extending `OpenSMTPError`. **Branch on the class or on `.code` - never parse `.message`.** The `retryable` flag is the one to act on.

```ts
import { OpenSMTP, SuppressedError, OpenSMTPError } from 'opensmtp';

try {
  await mail.send({ to: 'user@example.com', subject: 'Hi', htmlBody: '<b>Hi</b>' });
} catch (err) {
  if (err instanceof SuppressedError) {
    // This address hard-bounced before - stop mailing it.
  } else if (err instanceof OpenSMTPError && err.retryable) {
    await enqueueForLater(); // a temporary failure - retrying can help
  } else {
    throw err;               // permanent - retrying won't help
  }
}
```

| Exception | `code` | Retryable | Meaning |
| :--- | :--- | :---: | :--- |
| `ValidationError` | `VALIDATION_ERROR` | no | Bad address, both bodies empty, oversize. |
| `AuthError` | `AUTH_REQUIRED` | no | Missing/invalid engine token. |
| `DNSError` | `DNS_ERROR` | yes | MX lookup failed or returned no usable host. |
| `ConnectionError` | `CONNECTION_ERROR` | yes | TCP connect failed - classically a blocked port 25. |
| `TLSError` | `TLS_ERROR` | no | STARTTLS or certificate verification failed. |
| `RelayAuthError` | `RELAY_AUTH_ERROR` | no | The relay rejected your credentials. |
| `SMTPTemporaryError` | `SMTP_TEMPORARY` | yes | Recipient returned 4xx after retries. |
| `SMTPPermanentError` | `SMTP_PERMANENT` | no | Recipient returned 5xx - mailbox gone/blocked. |
| `DKIMError` | `DKIM_ERROR` | no | Key unreadable or unusable. |
| `RateLimitedError` | `RATE_LIMITED` | yes | Local rate limiter shed the request. |
| `SuppressedError` | `SUPPRESSED` | no | Recipient is on the local suppression list. |
| `TimeoutError` | `TIMEOUT` | yes | Operation exceeded the configured timeout. |
| `PartialDeliveryError` | `PARTIAL_DELIVERY` | no | Some recipients accepted, others rejected. |
| `InternalError` | `INTERNAL` | no | An engine bug - should never surface. |

Every error also carries `.smtpCode`, `.smtpEnhanced`, `.recipient`, and `.attempts` when the engine reports them. `PartialDeliveryError` additionally exposes `.accepted: string[]` and `.rejected: RejectedRecipient[]` so you can retry only the addresses that failed.

---

## Direct vs. relay - which do I want?

| | **Direct mode** | **Relay mode** |
| :--- | :--- | :--- |
| Connects to | the *recipient's* mail server (port 25) | *your* SMTP server (e.g. 587) |
| Cost | free, no third party | uses an account you already have |
| Needs | a clean public IP, port 25 open, SPF/DKIM/PTR set | relay host + credentials |
| Best on | a VPS with a warmed IP | laptops, CI, serverless, blocked networks |

Not sure? Use `strategy: 'auto'`: it tries direct first and falls back to your relay, so the same code works in development and production. Residential ISPs and most serverless platforms block outbound port 25, so relay (or auto with a relay configured) is the reliable choice there.

---

## Framework usage

### Next.js (App Router)

Keep one module-scoped client and reuse it across requests:

```ts
// app/api/contact/route.ts
import { OpenSMTP, ValidationError, OpenSMTPError } from 'opensmtp';

const mail = new OpenSMTP({ from: 'website@mycompany.com' });

export async function POST(request: Request) {
  const { email, message } = await request.json();
  try {
    const result = await mail.send({
      to: 'support@mycompany.com',
      replyTo: email,
      subject: `Contact form: ${email}`,
      textBody: message,
    });
    return Response.json({ ok: true, messageId: result.messageId });
  } catch (err) {
    if (err instanceof ValidationError) return Response.json({ error: err.message }, { status: 400 });
    if (err instanceof OpenSMTPError) return Response.json({ error: err.code }, { status: 502 });
    throw err;
  }
}
```

### React → HTML

You own the HTML, so author it however you like - including a React component rendered to a static string:

```tsx
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { OpenSMTP } from 'opensmtp';

const html = renderToStaticMarkup(createElement(WelcomeEmail, { name: 'Ada' }));
await mail.send({ to: 'ada@example.com', subject: 'Welcome', htmlBody: `<!doctype html>${html}` });
```

More runnable examples in [`examples/`](./examples): quickstart, HTML with fallback, relay mode, attachments and inline images, bulk async with bounce handling, the Next.js route, and the React email above.

---

## CLI

```bash
npx opensmtp download   # fetch the engine binary for this platform into the cache
npx opensmtp which      # print the resolved binary path
npx opensmtp version    # print the target engine version
```

---

## Deliverability, honestly

OpenSMTP runs on *your* infrastructure, so inbox placement depends on *your* setup, not on us. To send domain mail that lands:

- **Port 25 must be open** for direct mode. Residential ISPs and serverless platforms block it - use relay mode there.
- **Set the DNS trinity:** SPF (which IPs may send for your domain), DKIM (sign with the private key, publish the public key), and DMARC (what to do on failure).
- **Set a matching reverse DNS (PTR)** record for your sending IP.

The [documentation site](https://opensmtp.dev/docs) walks through each of these.

---

## Links

- **Docs:** <https://opensmtp.dev/docs>
- **Engine (Go binary):** <https://github.com/OpenSMTP/core>
- **SDK monorepo (Python / Node / Go):** <https://github.com/OpenSMTP/sdks>
- **Local protocol spec:** [`../shared/PROTOCOL.md`](../shared/PROTOCOL.md)

---

## License

[MIT](./LICENSE) © 2026 Levi Chinecherem
