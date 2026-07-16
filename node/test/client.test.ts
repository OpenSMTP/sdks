import { Buffer } from 'node:buffer';
import { afterEach, describe, expect, it } from 'vitest';
import { OpenSMTP } from '../src/index.js';
import {
  AuthError,
  ConnectionError,
  DKIMError,
  DNSError,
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
import { makeClient } from './helpers.js';

let clients: OpenSMTP[] = [];
function client(opts = {}): OpenSMTP {
  const c = makeClient(opts);
  clients.push(c);
  return c;
}

afterEach(async () => {
  await Promise.all(clients.map((c) => c.close()));
  clients = [];
});

describe('send', () => {
  it('sends a 3-line message and returns a typed result', async () => {
    const mail = client();
    const res = await mail.send({ to: 'user@test.dev', subject: 'Hi', htmlBody: '<b>Hi</b>' });
    expect(res.ok).toBe(true);
    expect(res.accepted).toEqual(['user@test.dev']);
    expect(res.strategyUsed).toBe('direct');
    expect(res.tls.version).toBe('TLS1.3');
    expect(res.durationMs).toBeGreaterThanOrEqual(0);
  });

  it('normalizes a single recipient string into a list on the wire', async () => {
    const mail = client();
    const rendered = (await mail.render({ to: 'solo@test.dev', textBody: 'x' })) as any;
    expect(rendered.received.to).toEqual(['solo@test.dev']);
  });

  it('reports the relay strategy when configured for relay', async () => {
    const mail = client({ strategy: 'relay', relayHost: 'smtp.test.dev' });
    const res = await mail.send({ to: 'user@test.dev', textBody: 'x' });
    expect(res.strategyUsed).toBe('relay');
  });
});

describe('error mapping', () => {
  const cases: Array<[string, new (...a: any[]) => Error, boolean]> = [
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
  ];

  it.each(cases)('maps %s to its typed error with the right retryable flag', async (code, Ctor, retryable) => {
    const mail = client();
    const p = mail.send({ to: `err.${code}@test.dev`, textBody: 'x' });
    await expect(p).rejects.toBeInstanceOf(Ctor);
    await p.catch((e) => {
      expect(e.code).toBe(code);
      expect(e.retryable).toBe(retryable);
    });
  });

  it('carries SMTP diagnostics on a permanent bounce', async () => {
    const mail = client();
    await mail.send({ to: 'err.SMTP_PERMANENT@test.dev', textBody: 'x' }).catch((e: SMTPPermanentError) => {
      expect(e.smtpCode).toBe(550);
      expect(e.smtpEnhanced).toBe('5.1.1');
    });
  });

  it('raises PartialDeliveryError with both recipient lists', async () => {
    const mail = client();
    const p = mail.send({ to: ['partial@test.dev', 'bad@test.dev'], textBody: 'x' });
    await expect(p).rejects.toBeInstanceOf(PartialDeliveryError);
    await p.catch((e: PartialDeliveryError) => {
      expect(e.accepted).toEqual(['partial@test.dev']);
      expect(e.rejected[0]?.recipient).toBe('bad@test.dev');
      expect(e.rejected[0]?.smtpCode).toBe(550);
    });
  });
});

describe('attachments and serialization', () => {
  it('base64-encodes Buffer attachment content on the wire', async () => {
    const mail = client();
    const rendered = (await mail.render({
      to: 'user@test.dev',
      subject: 'files',
      htmlBody: '<p>see attached</p>',
      attachments: [{ filename: 'a.txt', content: Buffer.from('hello world') }],
      inlineImages: [{ cid: 'logo', filename: 'logo.png', content: Buffer.from([1, 2, 3]) }],
    })) as any;
    // The client deep-camelizes responses, so the echoed request comes back
    // camelized (inline_images -> inlineImages). The base64 content is what matters here.
    expect(rendered.received.attachments[0].content).toBe(Buffer.from('hello world').toString('base64'));
    expect(rendered.received.attachments[0].filename).toBe('a.txt');
    expect(rendered.received.inlineImages[0].cid).toBe('logo');
    expect(rendered.received.inlineImages[0].content).toBe(Buffer.from([1, 2, 3]).toString('base64'));
  });

  it('passes a base64 string through untouched and a file path by reference', async () => {
    const mail = client();
    const rendered = (await mail.render({
      to: 'user@test.dev',
      textBody: 'x',
      attachments: [
        { filename: 'b.txt', content: 'YWxyZWFkeQ==' },
        { filename: 'big.pdf', path: '/var/exports/big.pdf' },
      ],
    })) as any;
    expect(rendered.received.attachments[0].content).toBe('YWxyZWFkeQ==');
    expect(rendered.received.attachments[1].path).toBe('/var/exports/big.pdf');
    expect(rendered.received.attachments[1].content).toBeUndefined();
  });

  it('preserves custom header names verbatim (no case mangling)', async () => {
    const mail = client();
    const rendered = (await mail.render({
      to: 'user@test.dev',
      textBody: 'x',
      headers: { 'List-Unsubscribe': '<https://x.test/u/abc>', 'X-Entity-Ref-ID': '42' },
      unsubscribe: { url: 'https://x.test/u/abc', mailto: 'unsub@test.dev' },
      tracking: { opens: true, clicks: true, baseUrl: 'https://track.test' },
    })) as any;
    // Header names contain no `_`, so they survive the response camelization verbatim.
    expect(rendered.received.headers['List-Unsubscribe']).toBe('<https://x.test/u/abc>');
    expect(rendered.received.headers['X-Entity-Ref-ID']).toBe('42');
    expect(rendered.received.unsubscribe.mailto).toBe('unsub@test.dev');
    expect(rendered.received.tracking.baseUrl).toBe('https://track.test');
  });

  it('applies the client default from address when a message omits it', async () => {
    const mail = client();
    const rendered = (await mail.render({ to: 'user@test.dev', textBody: 'x' })) as any;
    expect(rendered.received.from).toBe('noreply@test.dev');
  });
});

describe('async, batch and jobs', () => {
  it('spools an async send and returns a queued job', async () => {
    const mail = client();
    const job = await mail.sendAsync({ to: 'user@test.dev', textBody: 'x' });
    expect(job.jobId).toBeTruthy();
    expect(job.status).toBe('queued');
  });

  it('polls a job through to a terminal sent state', async () => {
    const mail = client();
    const job = await mail.sendAsync({ to: 'user@test.dev', textBody: 'x' });
    let current = await mail.job(job.jobId); // sending
    current = await mail.job(job.jobId); // sent
    expect(current.status).toBe('sent');
    expect(current.result?.ok).toBe(true);
  });

  it('spools a batch and returns one job per message', async () => {
    const mail = client();
    const jobs = await mail.sendBatch([
      { to: 'a@test.dev', textBody: 'x' },
      { to: 'b@test.dev', textBody: 'y' },
    ]);
    expect(jobs).toHaveLength(2);
    expect(jobs[0]?.jobId).toBeTruthy();
  });

  it('lists jobs and filters by status', async () => {
    const mail = client();
    await mail.sendAsync({ to: 'user@test.dev', textBody: 'x' });
    const all = await mail.jobs();
    expect(all.length).toBeGreaterThan(0);
    const queued = await mail.jobs({ status: 'queued' });
    expect(queued.every((j) => j.status === 'queued')).toBe(true);
  });

  it('cancels a job', async () => {
    const mail = client();
    const job = await mail.sendAsync({ to: 'user@test.dev', textBody: 'x' });
    const cancelled = await mail.cancel(job.jobId);
    expect(cancelled.status).toBe('failed');
  });
});

describe('introspection', () => {
  it('reads the suppression list', async () => {
    const mail = client();
    const entries = await mail.suppression();
    expect(entries[0]?.recipient).toBe('dead@test.dev');
    expect(entries[0]?.reason).toBe('mailbox_not_found');
  });

  it('reports health without auth', async () => {
    const mail = client();
    const h = await mail.health();
    expect(h.status).toBe('ready');
    expect(h.inFlight).toBe(0);
  });

  it('reports version metadata', async () => {
    const mail = client();
    const v = await mail.version();
    expect(v.version).toBe('1.0.0');
    expect(v.commit).toBe('deadbee');
  });
});

describe('lifecycle', () => {
  it('starts lazily - construction does not spawn the engine', async () => {
    const mail = client();
    // No send yet; health forces the first connection.
    const h = await mail.health();
    expect(h.ok).toBe(true);
  });

  it('cleans up via await using (AsyncDisposable)', async () => {
    let health = false;
    {
      await using mail = makeClient();
      health = (await mail.health()).ok;
    }
    expect(health).toBe(true);
  });

  it('reconnects after close', async () => {
    const mail = client();
    await mail.send({ to: 'user@test.dev', textBody: 'x' });
    await mail.close();
    const res = await mail.send({ to: 'user@test.dev', textBody: 'y' });
    expect(res.ok).toBe(true);
  });
});
