import { describe, expect, it } from 'vitest';
import {
  AuthError,
  ConnectionError,
  DKIMError,
  DNSError,
  errorFromBody,
  InternalError,
  OpenSMTPError,
  PartialDeliveryError,
  RateLimitedError,
  RelayAuthError,
  SMTPPermanentError,
  SMTPTemporaryError,
  SuppressedError,
  TimeoutError,
  TLSError,
  ValidationError,
} from '../src/errors.js';

const CASES: Array<[string, new (...a: any[]) => OpenSMTPError, boolean]> = [
  ['VALIDATION_ERROR', ValidationError, false],
  ['AUTH_REQUIRED', AuthError, false],
  ['DNS_ERROR', DNSError, true],
  ['CONNECTION_ERROR', ConnectionError, true],
  ['TLS_ERROR', TLSError, false],
  ['RELAY_AUTH_ERROR', RelayAuthError, false],
  ['SMTP_TEMPORARY', SMTPTemporaryError, true],
  ['SMTP_PERMANENT', SMTPPermanentError, false],
  ['DKIM_ERROR', DKIMError, false],
  ['RATE_LIMITED', RateLimitedError, true],
  ['SUPPRESSED', SuppressedError, false],
  ['TIMEOUT', TimeoutError, true],
  ['INTERNAL', InternalError, false],
];

describe('errorFromBody', () => {
  it.each(CASES)('maps %s to the right class and retryable flag', (code, Ctor, retryable) => {
    const err = errorFromBody({ code, message: 'x', retryable });
    expect(err).toBeInstanceOf(Ctor);
    expect(err).toBeInstanceOf(OpenSMTPError);
    expect(err.code).toBe(code);
    expect(err.retryable).toBe(retryable);
  });

  it('falls back to a sane retryable default when the flag is absent', () => {
    expect(errorFromBody({ code: 'DNS_ERROR', message: 'x' }).retryable).toBe(true);
    expect(errorFromBody({ code: 'SMTP_PERMANENT', message: 'x' }).retryable).toBe(false);
  });

  it('carries the SMTP diagnostic fields through', () => {
    const err = errorFromBody({
      code: 'SMTP_PERMANENT',
      message: 'mailbox gone',
      retryable: false,
      smtpCode: 550,
      smtpEnhanced: '5.1.1',
      recipient: 'nope@test.dev',
      attempts: 2,
    });
    expect(err.smtpCode).toBe(550);
    expect(err.smtpEnhanced).toBe('5.1.1');
    expect(err.recipient).toBe('nope@test.dev');
    expect(err.attempts).toBe(2);
  });

  it('maps an unknown code onto the base class', () => {
    const err = errorFromBody({ code: 'MYSTERY', message: 'x' });
    expect(err).toBeInstanceOf(OpenSMTPError);
    expect(err.code).toBe('MYSTERY');
  });

  it('keeps a working name and message', () => {
    const err = errorFromBody({ code: 'VALIDATION_ERROR', message: 'bad address', retryable: false });
    expect(err.name).toBe('ValidationError');
    expect(err.message).toBe('bad address');
    expect(String(err)).toContain('bad address');
  });
});

describe('PartialDeliveryError', () => {
  it('exposes accepted and rejected recipients and is never retryable', () => {
    const err = new PartialDeliveryError('partial', ['ok@test.dev'], [
      { recipient: 'bad@test.dev', smtpCode: 550 },
    ]);
    expect(err.code).toBe('PARTIAL_DELIVERY');
    expect(err.retryable).toBe(false);
    expect(err.accepted).toEqual(['ok@test.dev']);
    expect(err.rejected[0]?.recipient).toBe('bad@test.dev');
    expect(err).toBeInstanceOf(OpenSMTPError);
  });
});
