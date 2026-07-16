import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { OpenSMTP } from '../src/index.js';
import type { OpenSMTPOptions } from '../src/index.js';

const here = dirname(fileURLToPath(import.meta.url));

/** Absolute path to the protocol stub that stands in for the engine binary. */
export const FAKE_BINARY = join(here, 'fake-binary.mjs');

/** Build a client wired to the stub binary. */
export function makeClient(options: OpenSMTPOptions = {}): OpenSMTP {
  return new OpenSMTP({
    binaryPath: FAKE_BINARY,
    from: 'noreply@test.dev',
    ...options,
  });
}

/** Is a process with this pid still alive? */
export function isAlive(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

/** Poll until `fn` returns truthy or the deadline passes. */
export async function waitFor(fn: () => boolean, timeoutMs = 3000): Promise<boolean> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (fn()) return true;
    await new Promise((r) => setTimeout(r, 20));
  }
  return false;
}
