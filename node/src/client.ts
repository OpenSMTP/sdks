/**
 * The public client. Construction is cheap; the engine is spawned lazily on the
 * first call that needs it, so `new OpenSMTP()` never blocks.
 */

import { resolveBinary } from './binary.js';
import { buildEnv } from './config.js';
import { request, type Connection } from './http.js';
import { resolveLogger } from './logger.js';
import { serializeMessage } from './message.js';
import { EngineProcess } from './process.js';
import type {
  Health,
  Job,
  JobFilter,
  Logger,
  Message,
  OpenSMTPOptions,
  RenderResult,
  SendResult,
  SuppressionEntry,
  Version,
} from './types.js';

// Guarantee `Symbol.asyncDispose` exists on runtimes that predate it (Node < 20.4),
// so `await using` and the disposer method below both work on Node 18.
{
  const S = Symbol as { asyncDispose?: symbol };
  if (!S.asyncDispose) {
    Object.defineProperty(Symbol, 'asyncDispose', { value: Symbol.for('Symbol.asyncDispose') });
  }
}

/**
 * A local mail engine client.
 *
 * ```ts
 * const mail = new OpenSMTP({ from: 'noreply@acme.com' });
 * await mail.send({ to: 'user@example.com', subject: 'Hi', htmlBody: '<b>Hi</b>' });
 * await mail.close();
 * ```
 */
export class OpenSMTP implements AsyncDisposable {
  #options: OpenSMTPOptions;
  #logger: Logger;
  #engine: EngineProcess | null = null;
  #connection: Connection | null = null;
  #starting: Promise<Connection> | null = null;

  constructor(options: OpenSMTPOptions = {}) {
    this.#options = options;
    this.#logger = resolveLogger(options.debug);
  }

  /** Ensure the engine is running and return its loopback connection details. */
  async #connect(): Promise<Connection> {
    if (this.#connection) return this.#connection;
    if (this.#starting) return this.#starting;

    this.#starting = (async (): Promise<Connection> => {
      const command = await resolveBinary({ binaryPath: this.#options.binaryPath });
      const engine = new EngineProcess({
        command,
        args: this.#options.binaryArgs,
        env: buildEnv(this.#options),
        logger: this.#logger,
        shutdownTimeoutMs: this.#options.shutdownTimeoutMs,
      });
      this.#engine = engine;
      const { port, token } = await engine.start();
      const conn: Connection = { port, token, host: this.#options.host };
      this.#connection = conn;
      return conn;
    })();

    try {
      return await this.#starting;
    } catch (err) {
      // Reset so a later call can retry from scratch.
      this.#starting = null;
      this.#engine = null;
      this.#connection = null;
      throw err;
    } finally {
      this.#starting = null;
    }
  }

  /**
   * Send a message synchronously and resolve once delivery is decided.
   * Throws a typed error on failure (see {@link OpenSMTPError}).
   */
  async send(message: Message): Promise<SendResult> {
    const conn = await this.#connect();
    return request<SendResult>(conn, {
      method: 'POST',
      path: '/v1/send',
      body: serializeMessage(message, this.#ctx()),
    });
  }

  /**
   * Spool a message and return immediately with a {@link Job}. Poll {@link job}
   * for its outcome. This is the right shape for bulk sending.
   */
  async sendAsync(message: Message): Promise<Job> {
    const conn = await this.#connect();
    return request<Job>(conn, {
      method: 'POST',
      path: '/v1/send',
      body: serializeMessage(message, { ...this.#ctx(), async: true }),
    });
  }

  /** Spool an array of messages; returns one {@link Job} per message. */
  async sendBatch(messages: Message[]): Promise<Job[]> {
    const conn = await this.#connect();
    const ctx = this.#ctx();
    const payload = { messages: messages.map((m) => serializeMessage(m, ctx)) };
    const res = await request<{ jobs?: Job[] } | Job[]>(conn, {
      method: 'POST',
      path: '/v1/send/batch',
      body: payload,
    });
    if (Array.isArray(res)) return res;
    return res.jobs ?? [];
  }

  /**
   * Build the full MIME message and return it without sending anything.
   * Ideal for unit-testing templates in CI.
   */
  async render(message: Message): Promise<RenderResult> {
    const conn = await this.#connect();
    return request<RenderResult>(conn, {
      method: 'POST',
      path: '/v1/render',
      body: serializeMessage(message, this.#ctx()),
    });
  }

  /** Fetch the current state of a spooled job. */
  async job(id: string): Promise<Job> {
    const conn = await this.#connect();
    return request<Job>(conn, { path: `/v1/jobs/${encodeURIComponent(id)}` });
  }

  /** List spooled/in-flight jobs, optionally filtered by status. */
  async jobs(filter: JobFilter = {}): Promise<Job[]> {
    const conn = await this.#connect();
    const query = filter.status ? `?status=${encodeURIComponent(filter.status)}` : '';
    const res = await request<{ jobs?: Job[] } | Job[]>(conn, { path: `/v1/jobs${query}` });
    if (Array.isArray(res)) return res;
    return res.jobs ?? [];
  }

  /** Cancel a job that has not yet been handed to a remote server. */
  async cancel(id: string): Promise<Job> {
    const conn = await this.#connect();
    return request<Job>(conn, {
      method: 'DELETE',
      path: `/v1/jobs/${encodeURIComponent(id)}`,
    });
  }

  /** Read the local hard-bounce suppression list. */
  async suppression(): Promise<SuppressionEntry[]> {
    const conn = await this.#connect();
    const res = await request<{ entries?: SuppressionEntry[] } | SuppressionEntry[]>(conn, {
      path: '/v1/suppression',
    });
    if (Array.isArray(res)) return res;
    return res.entries ?? [];
  }

  /** Engine liveness/readiness (unauthenticated). */
  async health(): Promise<Health> {
    const conn = await this.#connect();
    return request<Health>(conn, { path: '/v1/health', noAuth: true });
  }

  /** Engine build metadata (unauthenticated). */
  async version(): Promise<Version> {
    const conn = await this.#connect();
    return request<Version>(conn, { path: '/v1/version', noAuth: true });
  }

  /** Stop the engine, draining in-flight sends first. Safe to call repeatedly. */
  async close(): Promise<void> {
    const engine = this.#engine;
    this.#engine = null;
    this.#connection = null;
    if (engine) await engine.close();
  }

  /** Enables `await using mail = new OpenSMTP()` for automatic cleanup. */
  async [Symbol.asyncDispose](): Promise<void> {
    await this.close();
  }

  #ctx(): { defaultFrom?: string; defaultFromName?: string } {
    return { defaultFrom: this.#options.from, defaultFromName: this.#options.fromName };
  }
}
