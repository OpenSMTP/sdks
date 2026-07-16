import type { Logger } from './types.js';

/** A logger that discards everything. The default when `debug` is off. */
export const noopLogger: Logger = {
  debug() {},
  info() {},
  warn() {},
  error() {},
};

/** A logger that writes engine output to stderr, prefixed for clarity. */
export const consoleLogger: Logger = {
  debug: (...a) => console.error('[opensmtp]', ...a),
  info: (...a) => console.error('[opensmtp]', ...a),
  warn: (...a) => console.error('[opensmtp]', ...a),
  error: (...a) => console.error('[opensmtp]', ...a),
};

/** Resolve the caller's `debug` option to a concrete logger. */
export function resolveLogger(debug: boolean | Logger | undefined): Logger {
  if (!debug) return noopLogger;
  if (debug === true) return consoleLogger;
  return debug;
}
