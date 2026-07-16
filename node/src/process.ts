/**
 * Engine process lifecycle.
 *
 * Spawns the binary, reads its stdout for the two handshake lines
 * (`READY_ON_PORT` / `READY_TOKEN`), then keeps draining stdout so the pipe
 * buffer can never fill and deadlock the engine. On shutdown it sends SIGTERM,
 * waits the drain window, and escalates to SIGKILL only if the engine overstays.
 */

import { spawn, type ChildProcess } from 'node:child_process';
import type { Logger } from './types.js';

/** What the SDK learns from a completed handshake. */
export interface Handshake {
  port: number;
  token: string;
}

/** Construction parameters for a {@link EngineProcess}. */
export interface EngineProcessOptions {
  command: string;
  args?: string[];
  env?: NodeJS.ProcessEnv;
  logger: Logger;
  /** Milliseconds to wait for the handshake before giving up. */
  startTimeoutMs?: number;
  /** Milliseconds to wait after SIGTERM before sending SIGKILL. */
  shutdownTimeoutMs?: number;
}

const READY_PORT_PREFIX = 'READY_ON_PORT:';
const READY_TOKEN_PREFIX = 'READY_TOKEN:';

export class EngineProcess {
  #opts: EngineProcessOptions;
  #child: ChildProcess | null = null;
  #stdoutBuffer = '';
  #stderrChunks: string[] = [];
  #port?: number;
  #token?: string;
  #handshake: Promise<Handshake> | null = null;
  #exitHandler: (() => void) | null = null;
  #closed = false;

  constructor(opts: EngineProcessOptions) {
    this.#opts = opts;
  }

  /** Whether the process is currently running. */
  get running(): boolean {
    return this.#child != null && this.#child.exitCode == null && !this.#closed;
  }

  /** The child process id, or undefined before spawn / after exit. */
  get pid(): number | undefined {
    return this.#child?.pid;
  }

  /**
   * Spawn the engine and resolve once the handshake completes. Idempotent: a
   * second call returns the in-flight or completed handshake.
   */
  start(): Promise<Handshake> {
    if (this.#handshake) return this.#handshake;

    this.#handshake = new Promise<Handshake>((resolve, reject) => {
      let settled = false;
      const child = spawn(this.#opts.command, this.#opts.args ?? [], {
        env: this.#opts.env ?? process.env,
        stdio: ['pipe', 'pipe', 'pipe'],
      });
      this.#child = child;

      const startTimeout = setTimeout(() => {
        if (settled) return;
        settled = true;
        this.#kill('SIGKILL');
        reject(
          new Error(
            `OpenSMTP: engine did not report readiness within ${
              this.#opts.startTimeoutMs ?? 15000
            }ms`,
          ),
        );
      }, this.#opts.startTimeoutMs ?? 15000);

      const finishHandshake = (): void => {
        if (settled) return;
        if (this.#port == null || this.#token == null) return;
        settled = true;
        clearTimeout(startTimeout);
        resolve({ port: this.#port, token: this.#token });
      };

      child.stdout?.setEncoding('utf8');
      child.stdout?.on('data', (chunk: string) => {
        this.#onStdout(chunk, finishHandshake);
      });

      child.stderr?.setEncoding('utf8');
      child.stderr?.on('data', (chunk: string) => {
        this.#stderrChunks.push(chunk);
        this.#opts.logger.debug(chunk.replace(/\n$/, ''));
      });

      child.on('error', (err) => {
        if (settled) return;
        settled = true;
        clearTimeout(startTimeout);
        reject(new Error(`OpenSMTP: failed to spawn engine (${err.message})`));
      });

      child.on('exit', (code, signal) => {
        if (!settled) {
          settled = true;
          clearTimeout(startTimeout);
          const stderr = this.#stderrChunks.join('').trim();
          reject(
            new Error(
              `OpenSMTP: engine exited before handshake (code=${code ?? 'null'}, signal=${
                signal ?? 'null'
              })${stderr ? `\n--- engine stderr ---\n${stderr}` : ''}`,
            ),
          );
        }
      });

      // Ensure a leaked client never orphans the engine.
      this.#exitHandler = () => this.#kill('SIGKILL');
      process.once('exit', this.#exitHandler);
    });

    return this.#handshake;
  }

  #onStdout(chunk: string, finishHandshake: () => void): void {
    // Before the handshake we scan line-by-line for the two prefixes. After it,
    // we keep draining but hand each line to the debug logger.
    this.#stdoutBuffer += chunk;
    let idx: number;
    while ((idx = this.#stdoutBuffer.indexOf('\n')) >= 0) {
      const line = this.#stdoutBuffer.slice(0, idx);
      this.#stdoutBuffer = this.#stdoutBuffer.slice(idx + 1);
      this.#onLine(line, finishHandshake);
    }
  }

  #onLine(rawLine: string, finishHandshake: () => void): void {
    const line = rawLine.replace(/\r$/, '');
    if (this.#port == null && line.startsWith(READY_PORT_PREFIX)) {
      const port = Number.parseInt(line.slice(READY_PORT_PREFIX.length).trim(), 10);
      if (Number.isInteger(port) && port > 0) {
        this.#port = port;
        finishHandshake();
      }
      return;
    }
    if (this.#token == null && line.startsWith(READY_TOKEN_PREFIX)) {
      this.#token = line.slice(READY_TOKEN_PREFIX.length).trim();
      finishHandshake();
      return;
    }
    // Post-handshake structured logs (or anything else) go to the debug logger.
    if (line.length > 0) this.#opts.logger.debug(line);
  }

  #kill(signal: NodeJS.Signals): void {
    const child = this.#child;
    if (!child || child.exitCode != null) return;
    try {
      child.kill(signal);
    } catch {
      /* already gone */
    }
  }

  /**
   * Gracefully stop the engine: SIGTERM (and close stdin, the portable Windows
   * path), wait the drain window, then SIGKILL if it is still alive.
   */
  async close(): Promise<void> {
    if (this.#closed) return;
    this.#closed = true;
    if (this.#exitHandler) {
      process.removeListener('exit', this.#exitHandler);
      this.#exitHandler = null;
    }

    const child = this.#child;
    if (!child || child.exitCode != null) return;

    const exited = new Promise<void>((resolve) => {
      child.once('exit', () => resolve());
    });

    try {
      child.stdin?.end();
    } catch {
      /* ignore */
    }
    this.#kill('SIGTERM');

    const timeout = this.#opts.shutdownTimeoutMs ?? 10000;
    const timedOut = new Promise<'timeout'>((resolve) => {
      const t = setTimeout(() => resolve('timeout'), timeout);
      if (typeof t.unref === 'function') t.unref();
    });

    const outcome = await Promise.race([exited.then(() => 'exited' as const), timedOut]);
    if (outcome === 'timeout') {
      this.#kill('SIGKILL');
      await exited;
    }
    this.#child = null;
  }
}
