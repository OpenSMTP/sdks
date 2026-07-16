/**
 * Typed errors.
 *
 * The protocol assigns every failure a stable `code`. This module maps each
 * code onto a dedicated exception class so callers branch on `instanceof` or on
 * `.code` - and never parse `.message`, which is human-facing and may change.
 */

import type { ErrorBody, RejectedRecipient } from './types.js';

/** The full set of error codes the engine can return. */
export type ErrorCode =
  | 'VALIDATION_ERROR'
  | 'AUTH_REQUIRED'
  | 'DNS_ERROR'
  | 'CONNECTION_ERROR'
  | 'TLS_ERROR'
  | 'RELAY_AUTH_ERROR'
  | 'SMTP_TEMPORARY'
  | 'SMTP_PERMANENT'
  | 'DKIM_ERROR'
  | 'RATE_LIMITED'
  | 'SUPPRESSED'
  | 'TIMEOUT'
  | 'PARTIAL_DELIVERY'
  | 'INTERNAL';

/** Fields shared by every OpenSMTP error. */
export interface OpenSMTPErrorFields {
  code: string;
  retryable: boolean;
  smtpCode?: number;
  smtpEnhanced?: string;
  recipient?: string;
  attempts?: number;
  /** HTTP status the engine returned, when applicable. */
  status?: number;
}

/** Base class for every error the SDK raises. */
export class OpenSMTPError extends Error implements OpenSMTPErrorFields {
  readonly code: string;
  readonly retryable: boolean;
  readonly smtpCode?: number;
  readonly smtpEnhanced?: string;
  readonly recipient?: string;
  readonly attempts?: number;
  readonly status?: number;

  constructor(message: string, fields: OpenSMTPErrorFields) {
    super(message);
    this.name = new.target.name;
    this.code = fields.code;
    this.retryable = fields.retryable;
    this.smtpCode = fields.smtpCode;
    this.smtpEnhanced = fields.smtpEnhanced;
    this.recipient = fields.recipient;
    this.attempts = fields.attempts;
    this.status = fields.status;
    // Restore the prototype chain for transpile targets below ES2022.
    Object.setPrototypeOf(this, new.target.prototype);
  }
}

/** Malformed payload - bad address, both bodies empty, oversize. Not retryable. */
export class ValidationError extends OpenSMTPError {}
/** Missing or invalid bearer token. Not retryable. */
export class AuthError extends OpenSMTPError {}
/** MX lookup failed or returned no usable host. Retryable. */
export class DNSError extends OpenSMTPError {}
/** TCP connect failed or timed out - classically a blocked port 25. Retryable. */
export class ConnectionError extends OpenSMTPError {}
/** STARTTLS negotiation or certificate verification failed. Not retryable. */
export class TLSError extends OpenSMTPError {}
/** The relay rejected the supplied credentials. Not retryable. */
export class RelayAuthError extends OpenSMTPError {}
/** Recipient returned 4xx after retries were exhausted. Retryable. */
export class SMTPTemporaryError extends OpenSMTPError {}
/** Recipient returned 5xx - mailbox gone, blocked, rejected. Not retryable. */
export class SMTPPermanentError extends OpenSMTPError {}
/** DKIM key unreadable or unusable. Not retryable. */
export class DKIMError extends OpenSMTPError {}
/** The local rate limiter shed the request. Retryable. */
export class RateLimitedError extends OpenSMTPError {}
/** Recipient is on the local hard-bounce suppression list. Not retryable. */
export class SuppressedError extends OpenSMTPError {}
/** The whole operation exceeded the configured timeout. Retryable. */
export class TimeoutError extends OpenSMTPError {}
/** An engine-internal bug. Not retryable. */
export class InternalError extends OpenSMTPError {}

/**
 * Some recipients accepted, others rejected. Carries both lists so a caller can
 * retry only the rejected addresses without duplicating the accepted ones.
 */
export class PartialDeliveryError extends OpenSMTPError {
  readonly accepted: string[];
  readonly rejected: RejectedRecipient[];

  constructor(
    message: string,
    accepted: string[],
    rejected: RejectedRecipient[],
    fields?: Partial<OpenSMTPErrorFields>,
  ) {
    super(message, {
      code: 'PARTIAL_DELIVERY',
      retryable: false,
      status: 207,
      ...fields,
    });
    this.accepted = accepted;
    this.rejected = rejected;
  }
}

const CODE_TO_CLASS: Record<string, new (m: string, f: OpenSMTPErrorFields) => OpenSMTPError> = {
  VALIDATION_ERROR: ValidationError,
  AUTH_REQUIRED: AuthError,
  DNS_ERROR: DNSError,
  CONNECTION_ERROR: ConnectionError,
  TLS_ERROR: TLSError,
  RELAY_AUTH_ERROR: RelayAuthError,
  SMTP_TEMPORARY: SMTPTemporaryError,
  SMTP_PERMANENT: SMTPPermanentError,
  DKIM_ERROR: DKIMError,
  RATE_LIMITED: RateLimitedError,
  SUPPRESSED: SuppressedError,
  TIMEOUT: TimeoutError,
  INTERNAL: InternalError,
};

/**
 * The engine's declared retryability is authoritative. This fallback is only
 * consulted when a response omits the flag (it never should), so the SDK still
 * gives a sane answer rather than defaulting everything to `false`.
 */
const RETRYABLE_BY_CODE: Record<string, boolean> = {
  VALIDATION_ERROR: false,
  AUTH_REQUIRED: false,
  DNS_ERROR: true,
  CONNECTION_ERROR: true,
  TLS_ERROR: false,
  RELAY_AUTH_ERROR: false,
  SMTP_TEMPORARY: true,
  SMTP_PERMANENT: false,
  DKIM_ERROR: false,
  RATE_LIMITED: true,
  SUPPRESSED: false,
  TIMEOUT: true,
  INTERNAL: false,
};

/** Build the correct typed error from a protocol error body. */
export function errorFromBody(body: ErrorBody, status?: number): OpenSMTPError {
  const code = body.code ?? 'INTERNAL';
  const retryable = body.retryable ?? RETRYABLE_BY_CODE[code] ?? false;
  const Ctor = CODE_TO_CLASS[code] ?? OpenSMTPError;
  return new Ctor(body.message ?? code, {
    code,
    retryable,
    smtpCode: body.smtpCode,
    smtpEnhanced: body.smtpEnhanced,
    recipient: body.recipient,
    attempts: body.attempts,
    status,
  });
}
