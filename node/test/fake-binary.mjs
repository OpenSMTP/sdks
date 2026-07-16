#!/usr/bin/env node
// A protocol stub standing in for the real engine binary. It emits the two
// handshake lines, then serves /v1/* over loopback exactly as PROTOCOL.md
// specifies - enough for the SDK's test suite to run without a compiled engine.
//
// Behaviour hooks (via the recipient address, so tests stay declarative):
//   err.<CODE>@test.dev   -> respond with that error code and its HTTP status
//   partial@test.dev      -> respond 207 partial delivery
//   anything else         -> respond 200 success
//
// Extra env hooks:
//   OPENSMTP_TEST_PIDFILE       write our pid here at startup
//   OPENSMTP_TEST_CRASH         print a line to stderr and exit(3) before handshake
//   OPENSMTP_TEST_FLOOD_LOGS    emit N stdout log lines after handshake (deadlock test)

import http from 'node:http';
import { randomBytes } from 'node:crypto';
import { writeFileSync } from 'node:fs';

const ERROR_TABLE = {
  VALIDATION_ERROR: { status: 400, retryable: false },
  AUTH_REQUIRED: { status: 401, retryable: false },
  DNS_ERROR: { status: 502, retryable: true },
  CONNECTION_ERROR: { status: 502, retryable: true },
  TLS_ERROR: { status: 502, retryable: false },
  RELAY_AUTH_ERROR: { status: 502, retryable: false },
  SMTP_TEMPORARY: { status: 502, retryable: true },
  SMTP_PERMANENT: { status: 502, retryable: false },
  DKIM_ERROR: { status: 500, retryable: false },
  RATE_LIMITED: { status: 429, retryable: true },
  SUPPRESSED: { status: 409, retryable: false },
  TIMEOUT: { status: 504, retryable: true },
  INTERNAL: { status: 500, retryable: false },
};

if (process.env.OPENSMTP_TEST_CRASH) {
  process.stderr.write('fatal: OPENSMTP_RELAY_HOST is required in relay mode\n');
  process.exit(3);
}

if (process.env.OPENSMTP_TEST_PIDFILE) {
  writeFileSync(process.env.OPENSMTP_TEST_PIDFILE, String(process.pid));
}

const token = process.env.OPENSMTP_AUTH_TOKEN || randomBytes(32).toString('hex');
const jobs = new Map();
let jobSeq = 0;

function makeJob(messageId) {
  const id = `01J${String(++jobSeq).padStart(13, '0')}`;
  jobs.set(id, { job_id: id, status: 'queued', message_id: messageId, attempts: 0 });
  return jobs.get(id);
}

function advance(job) {
  // Walk queued -> sending -> sent on successive polls so tests observe progress.
  if (job.status === 'queued') job.status = 'sending';
  else if (job.status === 'sending') {
    job.status = 'sent';
    job.attempts = 1;
    job.result = successBody(job.message_id, ['recipient@test.dev']);
  }
  return job;
}

function successBody(messageId, accepted) {
  return {
    ok: true,
    message_id: messageId || `<${Date.now()}.abc@test.dev>`,
    strategy_used: process.env.OPENSMTP_STRATEGY === 'relay' ? 'relay' : 'direct',
    accepted,
    mx_host: 'mx.test.dev',
    attempts: 1,
    duration_ms: 12,
    dkim_signed: Boolean(process.env.OPENSMTP_DKIM_SELECTOR),
    tls: { used: true, version: 'TLS1.3', verified: true },
  };
}

function recipients(body) {
  const to = body.to;
  if (Array.isArray(to)) return to;
  if (typeof to === 'string') return [to];
  return [];
}

function readBody(req) {
  return new Promise((resolve) => {
    let data = '';
    req.on('data', (c) => (data += c));
    req.on('end', () => {
      try {
        resolve(data ? JSON.parse(data) : {});
      } catch {
        resolve({});
      }
    });
  });
}

function send(res, status, obj) {
  const text = JSON.stringify(obj);
  res.writeHead(status, { 'Content-Type': 'application/json' });
  res.end(text);
}

function errorFor(code, recipient) {
  const meta = ERROR_TABLE[code] || ERROR_TABLE.INTERNAL;
  return {
    status: meta.status,
    body: {
      ok: false,
      error: {
        code,
        message: `simulated ${code}`,
        retryable: meta.retryable,
        smtp_code: code === 'SMTP_PERMANENT' ? 550 : code === 'SMTP_TEMPORARY' ? 451 : undefined,
        smtp_enhanced: code === 'SMTP_PERMANENT' ? '5.1.1' : undefined,
        recipient,
        attempts: 1,
      },
    },
  };
}

function triggerFrom(rcpts) {
  for (const r of rcpts) {
    const local = String(r).split('@')[0];
    if (local.startsWith('err.')) return { kind: 'error', code: local.slice(4) };
    if (local === 'partial') return { kind: 'partial' };
  }
  return { kind: 'ok' };
}

const server = http.createServer(async (req, res) => {
  const url = new URL(req.url, 'http://127.0.0.1');
  const path = url.pathname;
  const authOptional = path === '/v1/health' || path === '/v1/version';

  if (!authOptional) {
    const auth = req.headers['authorization'] || '';
    if (auth !== `Bearer ${token}`) {
      return send(res, 401, { ok: false, error: { code: 'AUTH_REQUIRED', message: 'missing token', retryable: false } });
    }
  }

  if (path === '/v1/health') return send(res, 200, { ok: true, status: 'ready', uptime_s: 1, in_flight: 0, version: '1.0.0' });
  if (path === '/v1/version') return send(res, 200, { version: '1.0.0', commit: 'deadbee', built_at: '2026-07-16T09:00:00Z', go: 'go1.26.5', os: 'linux', arch: 'amd64' });

  if (path === '/v1/suppression' && req.method === 'GET') {
    return send(res, 200, {
      ok: true,
      entries: [
        { recipient: 'dead@test.dev', reason: 'mailbox_not_found', smtp_code: 550, smtp_enhanced: '5.1.1', created_at: '2026-07-16T09:00:00Z' },
      ],
    });
  }

  if (path === '/v1/jobs' && req.method === 'GET') {
    const status = url.searchParams.get('status');
    let list = [...jobs.values()];
    if (status) list = list.filter((j) => j.status === status);
    return send(res, 200, { ok: true, jobs: list });
  }

  const jobMatch = path.match(/^\/v1\/jobs\/([^/]+)$/);
  if (jobMatch) {
    const id = decodeURIComponent(jobMatch[1]);
    const job = jobs.get(id);
    if (!job) return send(res, 404, { ok: false, error: { code: 'VALIDATION_ERROR', message: 'no such job', retryable: false } });
    if (req.method === 'DELETE') {
      job.status = 'failed';
      job.error = { code: 'INTERNAL', message: 'cancelled', retryable: false };
      return send(res, 200, { ok: true, ...job });
    }
    return send(res, 200, { ok: true, ...advance(job) });
  }

  if (path === '/v1/render' && req.method === 'POST') {
    const body = await readBody(req);
    return send(res, 200, {
      ok: true,
      message_id: '<rendered@test.dev>',
      size_bytes: 1234,
      mime: 'MIME-Version: 1.0\r\nSubject: test\r\n',
      received: body, // echoed so tests can assert wire serialization
    });
  }

  if (path === '/v1/send/batch' && req.method === 'POST') {
    const body = await readBody(req);
    const msgs = Array.isArray(body.messages) ? body.messages : [];
    const created = msgs.map((m) => makeJob(`<batch-${recipients(m)[0]}@test.dev>`));
    return send(res, 202, { ok: true, jobs: created });
  }

  if (path === '/v1/send' && req.method === 'POST') {
    const body = await readBody(req);
    const rcpts = recipients(body);
    const trig = triggerFrom(rcpts);

    if (trig.kind === 'error') {
      const { status, body: errBody } = errorFor(trig.code, rcpts[0]);
      return send(res, status, errBody);
    }
    if (trig.kind === 'partial') {
      return send(res, 207, {
        ok: false,
        code: 'PARTIAL_DELIVERY',
        accepted: [rcpts[0]],
        rejected: [{ recipient: rcpts[1] || 'bad@test.dev', smtp_code: 550, smtp_enhanced: '5.1.1', message: 'no such mailbox' }],
      });
    }
    if (body.async) {
      const job = makeJob(`<async@test.dev>`);
      return send(res, 202, { ok: true, job_id: job.job_id, status: 'queued', message_id: job.message_id });
    }
    return send(res, 200, successBody(undefined, rcpts));
  }

  return send(res, 404, { ok: false, error: { code: 'INTERNAL', message: 'not found', retryable: false } });
});

const host = process.env.OPENSMTP_HOST || '127.0.0.1';
const port = Number(process.env.OPENSMTP_PORT || 0);
server.listen(port, host, () => {
  const addr = server.address();
  process.stdout.write(`READY_ON_PORT:${addr.port}\n`);
  process.stdout.write(`READY_TOKEN:${token}\n`);
  // A structured log line after the handshake, as the real engine emits.
  process.stdout.write(`{"level":"info","event":"ready","port":${addr.port}}\n`);

  const flood = Number(process.env.OPENSMTP_TEST_FLOOD_LOGS || 0);
  for (let i = 0; i < flood; i++) {
    process.stdout.write(`{"level":"debug","event":"noise","n":${i}}\n`);
  }
});

// Graceful shutdown on SIGTERM and on stdin close (the Windows-portable path).
function shutdown() {
  server.close(() => process.exit(0));
  setTimeout(() => process.exit(0), 50).unref();
}
process.on('SIGTERM', shutdown);
process.stdin.on('end', shutdown);
process.stdin.resume();
