import { execPath } from 'node:process';
import { describe, expect, it } from 'vitest';
import { EngineProcess } from '../src/process.js';
import { noopLogger } from '../src/logger.js';
import { FAKE_BINARY, isAlive, waitFor } from './helpers.js';

function engine(extraEnv: Record<string, string> = {}): EngineProcess {
  return new EngineProcess({
    command: execPath,
    args: [FAKE_BINARY],
    env: { ...process.env, OPENSMTP_PORT: '0', ...extraEnv },
    logger: noopLogger,
    shutdownTimeoutMs: 2000,
  });
}

describe('EngineProcess handshake', () => {
  it('parses READY_ON_PORT and READY_TOKEN from stdout', async () => {
    const proc = engine();
    const hs = await proc.start();
    expect(hs.port).toBeGreaterThan(0);
    expect(hs.token).toMatch(/^[0-9a-f]{64}$/);
    await proc.close();
  });

  it('start() is idempotent and returns the same handshake', async () => {
    const proc = engine();
    const a = await proc.start();
    const b = await proc.start();
    expect(a).toEqual(b);
    await proc.close();
  });

  it('keeps draining stdout so a flood of log lines cannot deadlock it', async () => {
    const proc = engine({ OPENSMTP_TEST_FLOOD_LOGS: '5000' });
    const hs = await proc.start();
    expect(hs.port).toBeGreaterThan(0);
    // If the pipe deadlocked, close() would hang; the test timeout guards it.
    await proc.close();
    expect(proc.running).toBe(false);
  });

  it('surfaces engine stderr when it crashes before the handshake', async () => {
    const proc = engine({ OPENSMTP_TEST_CRASH: '1' });
    await expect(proc.start()).rejects.toThrow(/OPENSMTP_RELAY_HOST is required/);
  });

  it('terminates the child on close()', async () => {
    const proc = engine();
    await proc.start();
    const pid = proc.pid!;
    expect(isAlive(pid)).toBe(true);
    await proc.close();
    expect(await waitFor(() => !isAlive(pid))).toBe(true);
  });

  it('close() is safe to call twice', async () => {
    const proc = engine();
    await proc.start();
    await proc.close();
    await expect(proc.close()).resolves.toBeUndefined();
  });
});
