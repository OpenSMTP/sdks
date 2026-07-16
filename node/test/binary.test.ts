import http from 'node:http';
import { createHash } from 'node:crypto';
import { gzipSync } from 'node:zlib';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  archToken,
  assetName,
  binaryName,
  downloadBinary,
  osToken,
  platformSlug,
  resolveBinary,
} from '../src/binary.js';

describe('platform mapping', () => {
  it('maps Node platform/arch tokens to release tokens', () => {
    expect(osToken('linux')).toBe('linux');
    expect(osToken('darwin')).toBe('darwin');
    expect(osToken('win32')).toBe('windows');
    expect(archToken('x64')).toBe('amd64');
    expect(archToken('arm64')).toBe('arm64');
    expect(platformSlug('linux', 'x64')).toBe('linux-amd64');
    expect(binaryName('win32')).toBe('opensmtp.exe');
    expect(binaryName('linux')).toBe('opensmtp');
    expect(assetName('linux', 'x64')).toBe('opensmtp_linux_amd64.gz');
  });

  it('rejects unsupported platforms and arches', () => {
    expect(() => osToken('aix' as NodeJS.Platform)).toThrow(/unsupported platform/);
    expect(() => archToken('mips')).toThrow(/unsupported architecture/);
  });
});

describe('resolveBinary resolution order', () => {
  const OLD = process.env.OPENSMTP_BINARY;
  afterEach(() => {
    if (OLD === undefined) delete process.env.OPENSMTP_BINARY;
    else process.env.OPENSMTP_BINARY = OLD;
  });

  it('honours an explicit binaryPath that exists', async () => {
    const path = await resolveBinary({
      binaryPath: '/opt/opensmtp',
      fileExists: async (p) => p === '/opt/opensmtp',
    });
    expect(path).toBe('/opt/opensmtp');
  });

  it('honours OPENSMTP_BINARY from the environment', async () => {
    process.env.OPENSMTP_BINARY = '/env/opensmtp';
    const path = await resolveBinary({ fileExists: async (p) => p === '/env/opensmtp' });
    expect(path).toBe('/env/opensmtp');
  });

  it('throws when the explicit binary is missing', async () => {
    await expect(
      resolveBinary({ binaryPath: '/nope', fileExists: async () => false, allowDownload: false }),
    ).rejects.toThrow(/does not exist/);
  });

  it('prefers a bundled binary over the cache and over downloading', async () => {
    delete process.env.OPENSMTP_BINARY;
    let downloaded = false;
    const path = await resolveBinary({
      // Only the bundled path exists.
      fileExists: async (p) => p.includes(`bin/${platformSlug()}/`),
      downloader: async () => {
        downloaded = true;
      },
    });
    expect(path).toContain(`bin/${platformSlug()}/`);
    expect(downloaded).toBe(false);
  });

  it('falls back to the cache when nothing is bundled', async () => {
    delete process.env.OPENSMTP_BINARY;
    let downloaded = false;
    // Only the versioned cache path contains "1.0.0"; the bundled path never does.
    const path = await resolveBinary({
      fileExists: async (p) => p.includes('1.0.0'),
      downloader: async () => {
        downloaded = true;
      },
    });
    expect(path).toContain('1.0.0');
    expect(downloaded).toBe(false);
  });

  it('downloads into the cache when no local binary is found', async () => {
    delete process.env.OPENSMTP_BINARY;
    let target = '';
    const path = await resolveBinary({
      fileExists: async () => false,
      downloader: async (dest) => {
        target = dest;
      },
    });
    expect(path).toBe(target);
    expect(path).toContain(binaryName());
  });

  it('refuses to download when allowDownload is false', async () => {
    delete process.env.OPENSMTP_BINARY;
    await expect(
      resolveBinary({ fileExists: async () => false, allowDownload: false }),
    ).rejects.toThrow(/downloading is disabled/);
  });
});

describe('downloadBinary checksum verification', () => {
  let server: http.Server;
  let base: string;
  let dir: string;
  const payload = Buffer.from('#!/bin/sh\necho engine\n');
  const compressed = gzipSync(payload);
  const goodSum = createHash('sha256').update(compressed).digest('hex');
  const asset = assetName();
  let checksumLine = `${goodSum}  ${asset}`;

  beforeEach(async () => {
    dir = mkdtempSync(join(tmpdir(), 'opensmtp-dl-'));
    server = http.createServer((req, res) => {
      if (req.url === `/${asset}`) {
        res.writeHead(200);
        res.end(compressed);
      } else if (req.url === '/checksums.txt') {
        res.writeHead(200);
        res.end(checksumLine + '\n');
      } else {
        res.writeHead(404);
        res.end('nope');
      }
    });
    await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
    const addr = server.address() as { port: number };
    base = `http://127.0.0.1:${addr.port}`;
    process.env.OPENSMTP_DOWNLOAD_BASE = base;
  });

  afterEach(() => {
    delete process.env.OPENSMTP_DOWNLOAD_BASE;
    checksumLine = `${goodSum}  ${asset}`;
    server.close();
    rmSync(dir, { recursive: true, force: true });
  });

  it('downloads, verifies, and decompresses the binary', async () => {
    const dest = join(dir, binaryName());
    await downloadBinary(dest);
    expect(readFileSync(dest)).toEqual(payload);
  });

  it('aborts on a checksum mismatch and installs nothing', async () => {
    checksumLine = `${'0'.repeat(64)}  ${asset}`;
    const dest = join(dir, binaryName());
    await expect(downloadBinary(dest)).rejects.toThrow(/checksum mismatch/);
    expect(() => readFileSync(dest)).toThrow();
  });

  it('fails clearly when no checksum is published for the asset', async () => {
    checksumLine = `${goodSum}  some-other-file.gz`;
    const dest = join(dir, binaryName());
    await expect(downloadBinary(dest)).rejects.toThrow(/no checksum published/);
  });
});
