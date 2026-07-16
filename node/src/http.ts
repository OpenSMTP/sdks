/**
 * The tiny HTTP client the SDK uses to talk to the engine over loopback.
 * Uses the global `fetch` (Node 18+); no third-party HTTP library.
 */

import { camelizeKeys } from './case.js';
import { errorFromBody, PartialDeliveryError } from './errors.js';
import type { ErrorBody, RejectedRecipient } from './types.js';

/** Connection details learned from the handshake. */
export interface Connection {
  port: number;
  token: string;
  host?: string;
}

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'DELETE';
  path: string;
  body?: unknown;
  /** Skip the bearer token (health/version are unauthenticated). */
  noAuth?: boolean;
  signal?: AbortSignal;
}

interface RawErrorEnvelope {
  ok?: boolean;
  error?: Record<string, unknown>;
  code?: string;
  accepted?: string[];
  rejected?: unknown[];
  message?: string;
}

function toErrorBody(raw: Record<string, unknown>): ErrorBody {
  const c = camelizeKeys<Record<string, unknown>>(raw);
  return {
    code: String(c.code ?? 'INTERNAL'),
    message: String(c.message ?? c.code ?? 'Unknown error'),
    retryable: typeof c.retryable === 'boolean' ? c.retryable : undefined,
    smtpCode: typeof c.smtpCode === 'number' ? c.smtpCode : undefined,
    smtpEnhanced: typeof c.smtpEnhanced === 'string' ? c.smtpEnhanced : undefined,
    recipient: typeof c.recipient === 'string' ? c.recipient : undefined,
    attempts: typeof c.attempts === 'number' ? c.attempts : undefined,
  };
}

/** Raise the correct typed error for a non-2xx response body. */
export function throwForError(status: number, raw: RawErrorEnvelope): never {
  // Partial delivery: 207 with both lists populated.
  if (status === 207 || raw.code === 'PARTIAL_DELIVERY') {
    const accepted = Array.isArray(raw.accepted) ? (raw.accepted as string[]) : [];
    const rejected = Array.isArray(raw.rejected)
      ? (raw.rejected.map((r) => camelizeKeys<RejectedRecipient>(r)) as RejectedRecipient[])
      : [];
    throw new PartialDeliveryError(
      raw.message ? String(raw.message) : `Partial delivery: ${rejected.length} recipient(s) rejected`,
      accepted,
      rejected,
      { status },
    );
  }

  const errObj = raw.error ?? (raw.code ? (raw as Record<string, unknown>) : undefined);
  if (errObj) {
    throw errorFromBody(toErrorBody(errObj), status);
  }
  throw errorFromBody({ code: 'INTERNAL', message: `HTTP ${status}` }, status);
}

/** Perform one request against the engine and return the parsed, camelized body. */
export async function request<T>(conn: Connection, opts: RequestOptions): Promise<T> {
  const host = conn.host ?? '127.0.0.1';
  const url = `http://${host}:${conn.port}${opts.path}`;
  const headers: Record<string, string> = {};
  if (!opts.noAuth) headers.Authorization = `Bearer ${conn.token}`;

  let bodyText: string | undefined;
  if (opts.body !== undefined) {
    headers['Content-Type'] = 'application/json';
    bodyText = JSON.stringify(opts.body);
  }

  let res: Response;
  try {
    res = await fetch(url, {
      method: opts.method ?? 'GET',
      headers,
      body: bodyText,
      signal: opts.signal,
    });
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    throw errorFromBody(
      { code: 'CONNECTION_ERROR', message: `Cannot reach engine: ${message}`, retryable: true },
      undefined,
    );
  }

  const text = await res.text();
  let parsed: unknown = undefined;
  if (text.length > 0) {
    try {
      parsed = JSON.parse(text);
    } catch {
      if (!res.ok) {
        throw errorFromBody({ code: 'INTERNAL', message: `HTTP ${res.status}: ${text}` }, res.status);
      }
    }
  }

  if (res.status === 207 || (!res.ok && res.status !== 202)) {
    throwForError(res.status, (parsed ?? {}) as RawErrorEnvelope);
  }

  return camelizeKeys<T>(parsed);
}
