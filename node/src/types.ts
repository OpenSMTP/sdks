/**
 * Public type surface for the OpenSMTP SDK.
 *
 * Every request and response object described by the local protocol has a
 * TypeScript counterpart here. Field names use idiomatic camelCase; the client
 * translates them to the wire format (snake_case) on the way out and back on the
 * way in, so callers never touch the JSON shape directly.
 */

/** Sending strategy. `auto` tries direct delivery first and falls back to a relay. */
export type Strategy = 'auto' | 'direct' | 'relay';

/** How the SDK reaches an SMTP relay when relay/auto mode is in play. */
export type RelayTLS = 'starttls' | 'tls' | 'none';

/** TLS enforcement policy for direct delivery. */
export type TLSPolicy = 'opportunistic' | 'required';

/** Durable-spool mode for the engine's queue. */
export type QueueMode = 'disk' | 'memory';

/** Log verbosity of the underlying engine. */
export type LogLevel = 'debug' | 'info' | 'warn' | 'error';

/** Log encoding of the underlying engine. */
export type LogFormat = 'json' | 'text';

/** A recipient field: a single address or a list of them. */
export type Recipients = string | string[];

/**
 * A file attached to a message. Provide the bytes one of two ways:
 * `content` (a Buffer or a base64 string) or `path` (streamed from disk by the
 * engine and never buffered in memory).
 */
export interface Attachment {
  /** File name shown to the recipient. */
  filename: string;
  /** MIME type. Sniffed from the file name when omitted. */
  contentType?: string;
  /** Inline bytes: a Buffer or a base64-encoded string. */
  content?: Buffer | Uint8Array | string;
  /** Absolute or working-dir-relative path streamed by the engine. */
  path?: string;
}

/**
 * An image embedded in the HTML body and referenced with `<img src="cid:...">`.
 */
export interface InlineImage {
  /** The `cid` used in the HTML, e.g. `logo` for `cid:logo`. Must be unique. */
  cid: string;
  /** File name for the part. */
  filename: string;
  /** MIME type. Sniffed from the file name when omitted. */
  contentType?: string;
  /** Inline bytes: a Buffer or a base64-encoded string. */
  content: Buffer | Uint8Array | string;
}

/** RFC 8058 one-click unsubscribe headers. At least one field should be set. */
export interface Unsubscribe {
  /** HTTPS endpoint that processes the one-click POST. */
  url?: string;
  /** `mailto:` address that also unsubscribes the recipient. */
  mailto?: string;
}

/**
 * Open/click tracking. Off unless present with a `baseUrl` you own and run.
 * The engine only rewrites markup; it never receives or stores a tracking hit.
 */
export interface Tracking {
  /** Append a 1x1 open-tracking pixel to the HTML part. */
  opens?: boolean;
  /** Rewrite `<a href>` targets through your tracking endpoint. */
  clicks?: boolean;
  /** Your own tracking endpoint. Tracking silently no-ops without it. */
  baseUrl?: string;
}

/**
 * A message to send. Only `to` plus one body is strictly required; `from`
 * defaults to the address configured on the client.
 */
export interface Message {
  /** Envelope sender. Falls back to the client's `from` option. */
  from?: string;
  /** Display name for the sender, encoded per RFC 2047 when non-ASCII. */
  fromName?: string;
  /** One or more recipients. */
  to: Recipients;
  /** Carbon-copy recipients. */
  cc?: Recipients;
  /** Blind carbon-copy recipients; stripped from headers, kept in RCPT TO. */
  bcc?: Recipients;
  /** `Reply-To` address. */
  replyTo?: string;
  /** Envelope sender (`return-path`); defaults to `from`. */
  returnPath?: string;
  /** Subject line. */
  subject?: string;
  /** Plain-text body. Derived from HTML when omitted. */
  textBody?: string;
  /** HTML body. */
  htmlBody?: string;
  /** Extra headers. May not override headers the engine owns. */
  headers?: Record<string, string>;
  /** File attachments. */
  attachments?: Attachment[];
  /** Images embedded in the HTML via `cid:`. */
  inlineImages?: InlineImage[];
  /** Per-message strategy override. */
  strategy?: Strategy;
  /** De-duplication key; a repeat send with the same key replays the result. */
  idempotencyKey?: string;
  /** Send even if the recipient is on the local suppression list. */
  skipSuppression?: boolean;
  /** RFC 8058 one-click unsubscribe headers. */
  unsubscribe?: Unsubscribe;
  /** Self-hosted open/click tracking. */
  tracking?: Tracking;
}

/** TLS details of a completed delivery. */
export interface TLSInfo {
  used: boolean;
  version?: string;
  verified?: boolean;
}

/** Successful `send` result. */
export interface SendResult {
  ok: true;
  /** RFC 5322 `Message-ID` of the delivered message. */
  messageId: string;
  /** Which strategy actually delivered the message. */
  strategyUsed: Strategy;
  /** Recipients the remote server accepted. */
  accepted: string[];
  /** MX host the message was delivered to (direct mode). */
  mxHost?: string;
  /** Delivery attempts made. */
  attempts: number;
  /** Wall-clock duration of the send in milliseconds. */
  durationMs: number;
  /** Whether the message was DKIM-signed. */
  dkimSigned: boolean;
  /** TLS details of the connection. */
  tls: TLSInfo;
  /** True when a prior send with the same idempotency key was replayed. */
  idempotentReplay?: boolean;
}

/** Result of `render` - the assembled MIME message, nothing sent. */
export interface RenderResult {
  ok: true;
  messageId: string;
  /** Size of the assembled message in bytes. */
  sizeBytes: number;
  /** The raw MIME message, CRLF line endings. */
  mime: string;
}

/** Lifecycle state of a spooled job. */
export type JobStatus = 'queued' | 'sending' | 'sent' | 'failed' | 'deferred';

/** A spooled/async job, as returned by `sendAsync`, `job`, and `jobs`. */
export interface Job {
  jobId: string;
  status: JobStatus;
  messageId?: string;
  attempts?: number;
  /** ISO-8601 timestamp of the next scheduled attempt, when deferred. */
  nextAttemptAt?: string;
  /** Populated once the job reaches `sent`. */
  result?: SendResult;
  /** Populated once the job reaches `failed`. */
  error?: ErrorBody;
  createdAt?: string;
  updatedAt?: string;
}

/** Filter for listing jobs. */
export interface JobFilter {
  status?: JobStatus;
}

/** A single entry on the hard-bounce suppression list. */
export interface SuppressionEntry {
  recipient: string;
  /** Stable bounce reason enum, e.g. `mailbox_not_found`. */
  reason?: string;
  smtpCode?: number;
  smtpEnhanced?: string;
  createdAt?: string;
}

/** Engine liveness/readiness. */
export interface Health {
  ok: boolean;
  status: 'ready' | 'draining';
  uptimeS: number;
  inFlight: number;
  version: string;
}

/** Engine build metadata. */
export interface Version {
  version: string;
  commit?: string;
  builtAt?: string;
  go?: string;
  os?: string;
  arch?: string;
}

/** The wire shape of an error, before it becomes a typed exception. */
export interface ErrorBody {
  code: string;
  message: string;
  retryable?: boolean;
  smtpCode?: number;
  smtpEnhanced?: string;
  recipient?: string;
  attempts?: number;
}

/** A single rejected recipient in a partial-delivery outcome. */
export interface RejectedRecipient {
  recipient: string;
  smtpCode?: number;
  smtpEnhanced?: string;
  message?: string;
}

/**
 * Options for constructing a client. Every field maps either to a protocol
 * environment variable passed to the engine, or to SDK-level behaviour.
 */
export interface OpenSMTPOptions {
  // ---- SDK behaviour ----
  /** Default envelope sender used when a message omits `from`. */
  from?: string;
  /** Default sender display name. */
  fromName?: string;
  /** Explicit path to the engine binary. Overrides all resolution. */
  binaryPath?: string;
  /** Extra arguments passed to the binary (mostly for testing). */
  binaryArgs?: string[];
  /** Print engine log lines. `true` uses the built-in debug logger. */
  debug?: boolean | Logger;
  /** Extra environment variables merged into the engine's environment. */
  env?: Record<string, string>;

  // ---- Engine configuration (protocol §6) ----
  strategy?: Strategy;
  host?: string;
  port?: number;
  authToken?: string;
  relayHost?: string;
  relayPort?: number;
  relayUsername?: string;
  relayPassword?: string;
  relayTls?: RelayTLS;
  dkimPrivateKey?: string;
  dkimPrivateKeyPem?: string;
  dkimDomain?: string;
  dkimSelector?: string;
  heloHost?: string;
  tlsPolicy?: TLSPolicy;
  tlsInsecureSkipVerify?: boolean;
  concurrency?: number;
  rateAdaptive?: boolean;
  rateLimitMs?: number;
  maxRetries?: number;
  retryBackoffMs?: number;
  timeoutMs?: number;
  shutdownTimeoutMs?: number;
  maxMessageSize?: number;
  queueMode?: QueueMode;
  queueDir?: string;
  webhookUrl?: string;
  webhookSecret?: string;
  logLevel?: LogLevel;
  logFormat?: LogFormat;
  metrics?: boolean;
}

/** A minimal structured logger the SDK writes engine output to. */
export interface Logger {
  debug(...args: unknown[]): void;
  info(...args: unknown[]): void;
  warn(...args: unknown[]): void;
  error(...args: unknown[]): void;
}
