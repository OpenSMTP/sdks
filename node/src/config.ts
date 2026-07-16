/**
 * Maps client options onto the protocol's environment variables (§6).
 * Kept as data so the mapping is trivially testable and impossible to drift.
 */

import type { OpenSMTPOptions } from './types.js';

type EnvMapEntry = {
  option: keyof OpenSMTPOptions;
  /** Serialize a defined value to its string env representation. */
  format?: (value: unknown) => string;
};

const bool = (v: unknown): string => (v ? 'true' : 'false');
const str = (v: unknown): string => String(v);

/** The full option → env-var table. Order is irrelevant. */
export const ENV_MAP: Record<string, EnvMapEntry> = {
  OPENSMTP_STRATEGY: { option: 'strategy' },
  OPENSMTP_HOST: { option: 'host' },
  OPENSMTP_PORT: { option: 'port', format: str },
  OPENSMTP_AUTH_TOKEN: { option: 'authToken' },
  OPENSMTP_RELAY_HOST: { option: 'relayHost' },
  OPENSMTP_RELAY_PORT: { option: 'relayPort', format: str },
  OPENSMTP_RELAY_USERNAME: { option: 'relayUsername' },
  OPENSMTP_RELAY_PASSWORD: { option: 'relayPassword' },
  OPENSMTP_RELAY_TLS: { option: 'relayTls' },
  OPENSMTP_DKIM_PRIVATE_KEY: { option: 'dkimPrivateKey' },
  OPENSMTP_DKIM_PRIVATE_KEY_PEM: { option: 'dkimPrivateKeyPem' },
  OPENSMTP_DKIM_DOMAIN: { option: 'dkimDomain' },
  OPENSMTP_DKIM_SELECTOR: { option: 'dkimSelector' },
  OPENSMTP_HELO_HOST: { option: 'heloHost' },
  OPENSMTP_TLS_POLICY: { option: 'tlsPolicy' },
  OPENSMTP_TLS_INSECURE_SKIP_VERIFY: { option: 'tlsInsecureSkipVerify', format: bool },
  OPENSMTP_CONCURRENCY: { option: 'concurrency', format: str },
  OPENSMTP_RATE_ADAPTIVE: { option: 'rateAdaptive', format: bool },
  OPENSMTP_RATE_LIMIT_MS: { option: 'rateLimitMs', format: str },
  OPENSMTP_MAX_RETRIES: { option: 'maxRetries', format: str },
  OPENSMTP_RETRY_BACKOFF_MS: { option: 'retryBackoffMs', format: str },
  OPENSMTP_TIMEOUT_MS: { option: 'timeoutMs', format: str },
  OPENSMTP_SHUTDOWN_TIMEOUT_MS: { option: 'shutdownTimeoutMs', format: str },
  OPENSMTP_MAX_MESSAGE_SIZE: { option: 'maxMessageSize', format: str },
  OPENSMTP_QUEUE_MODE: { option: 'queueMode' },
  OPENSMTP_QUEUE_DIR: { option: 'queueDir' },
  OPENSMTP_WEBHOOK_URL: { option: 'webhookUrl' },
  OPENSMTP_WEBHOOK_SECRET: { option: 'webhookSecret' },
  OPENSMTP_LOG_LEVEL: { option: 'logLevel' },
  OPENSMTP_LOG_FORMAT: { option: 'logFormat' },
  OPENSMTP_METRICS: { option: 'metrics', format: bool },
};

/**
 * Build the environment for the engine from the current process env plus the
 * caller's options. Explicit `options.env` entries win last.
 */
export function buildEnv(options: OpenSMTPOptions): NodeJS.ProcessEnv {
  const env: NodeJS.ProcessEnv = { ...process.env };

  // Loopback bind and kernel-assigned port unless the caller overrides them.
  if (options.host === undefined) env.OPENSMTP_HOST = env.OPENSMTP_HOST ?? '127.0.0.1';
  if (options.port === undefined) env.OPENSMTP_PORT = env.OPENSMTP_PORT ?? '0';

  for (const [name, entry] of Object.entries(ENV_MAP)) {
    const value = options[entry.option];
    if (value === undefined || value === null) continue;
    env[name] = entry.format ? entry.format(value) : str(value);
  }

  if (options.env) {
    for (const [k, v] of Object.entries(options.env)) env[k] = v;
  }

  return env;
}
