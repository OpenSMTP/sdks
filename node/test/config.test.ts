import { describe, expect, it } from 'vitest';
import { buildEnv, ENV_MAP } from '../src/config.js';

describe('buildEnv', () => {
  it('maps every documented option to its environment variable', () => {
    const env = buildEnv({
      strategy: 'relay',
      host: '0.0.0.0',
      port: 2525,
      authToken: 'secret',
      relayHost: 'smtp.example.com',
      relayPort: 587,
      relayUsername: 'user',
      relayPassword: 'pass',
      relayTls: 'starttls',
      dkimPrivateKey: '/keys/dkim.pem',
      dkimPrivateKeyPem: '-----BEGIN-----',
      dkimDomain: 'example.com',
      dkimSelector: 'mail',
      heloHost: 'mx.example.com',
      tlsPolicy: 'required',
      tlsInsecureSkipVerify: true,
      concurrency: 16,
      rateAdaptive: false,
      rateLimitMs: 1000,
      maxRetries: 5,
      retryBackoffMs: 60000,
      timeoutMs: 45000,
      shutdownTimeoutMs: 5000,
      maxMessageSize: 1000000,
      queueMode: 'memory',
      queueDir: '/var/spool',
      webhookUrl: 'https://hooks.example.com',
      webhookSecret: 'sh',
      logLevel: 'debug',
      logFormat: 'text',
      metrics: true,
    });

    expect(env.OPENSMTP_STRATEGY).toBe('relay');
    expect(env.OPENSMTP_HOST).toBe('0.0.0.0');
    expect(env.OPENSMTP_PORT).toBe('2525');
    expect(env.OPENSMTP_AUTH_TOKEN).toBe('secret');
    expect(env.OPENSMTP_RELAY_HOST).toBe('smtp.example.com');
    expect(env.OPENSMTP_RELAY_PORT).toBe('587');
    expect(env.OPENSMTP_RELAY_USERNAME).toBe('user');
    expect(env.OPENSMTP_RELAY_PASSWORD).toBe('pass');
    expect(env.OPENSMTP_RELAY_TLS).toBe('starttls');
    expect(env.OPENSMTP_DKIM_PRIVATE_KEY).toBe('/keys/dkim.pem');
    expect(env.OPENSMTP_DKIM_PRIVATE_KEY_PEM).toBe('-----BEGIN-----');
    expect(env.OPENSMTP_DKIM_DOMAIN).toBe('example.com');
    expect(env.OPENSMTP_DKIM_SELECTOR).toBe('mail');
    expect(env.OPENSMTP_HELO_HOST).toBe('mx.example.com');
    expect(env.OPENSMTP_TLS_POLICY).toBe('required');
    expect(env.OPENSMTP_TLS_INSECURE_SKIP_VERIFY).toBe('true');
    expect(env.OPENSMTP_CONCURRENCY).toBe('16');
    expect(env.OPENSMTP_RATE_ADAPTIVE).toBe('false');
    expect(env.OPENSMTP_RATE_LIMIT_MS).toBe('1000');
    expect(env.OPENSMTP_MAX_RETRIES).toBe('5');
    expect(env.OPENSMTP_RETRY_BACKOFF_MS).toBe('60000');
    expect(env.OPENSMTP_TIMEOUT_MS).toBe('45000');
    expect(env.OPENSMTP_SHUTDOWN_TIMEOUT_MS).toBe('5000');
    expect(env.OPENSMTP_MAX_MESSAGE_SIZE).toBe('1000000');
    expect(env.OPENSMTP_QUEUE_MODE).toBe('memory');
    expect(env.OPENSMTP_QUEUE_DIR).toBe('/var/spool');
    expect(env.OPENSMTP_WEBHOOK_URL).toBe('https://hooks.example.com');
    expect(env.OPENSMTP_WEBHOOK_SECRET).toBe('sh');
    expect(env.OPENSMTP_LOG_LEVEL).toBe('debug');
    expect(env.OPENSMTP_LOG_FORMAT).toBe('text');
    expect(env.OPENSMTP_METRICS).toBe('true');
  });

  it('defaults to a loopback bind and a kernel-assigned port', () => {
    const env = buildEnv({});
    expect(env.OPENSMTP_HOST).toBe('127.0.0.1');
    expect(env.OPENSMTP_PORT).toBe('0');
  });

  it('formats booleans as the strings "true"/"false"', () => {
    expect(buildEnv({ metrics: false }).OPENSMTP_METRICS).toBe('false');
    expect(buildEnv({ rateAdaptive: true }).OPENSMTP_RATE_ADAPTIVE).toBe('true');
  });

  it('lets explicit env overrides win last', () => {
    const env = buildEnv({ strategy: 'direct', env: { OPENSMTP_STRATEGY: 'relay', EXTRA: '1' } });
    expect(env.OPENSMTP_STRATEGY).toBe('relay');
    expect(env.EXTRA).toBe('1');
  });

  it('omits options that were not provided', () => {
    const env = buildEnv({});
    expect(env.OPENSMTP_RELAY_HOST).toBeUndefined();
    expect(env.OPENSMTP_DKIM_SELECTOR).toBeUndefined();
  });

  it('covers every option key exactly once in the env map', () => {
    const options = Object.values(ENV_MAP).map((e) => e.option);
    expect(new Set(options).size).toBe(options.length);
  });
});
