/**
 * Locating (and, if necessary, fetching) the engine binary.
 *
 * Resolution order, highest priority first:
 *   1. The `OPENSMTP_BINARY` environment variable, if it points at a real file.
 *   2. A binary bundled inside this package under `bin/<os>-<arch>/`.
 *   3. A previously downloaded binary in the per-user cache directory.
 *   4. A fresh download from the `core` GitHub Releases, verified by SHA-256.
 */

import { createHash } from 'node:crypto';
import { createWriteStream } from 'node:fs';
import { chmod, mkdir, rename, stat, unlink } from 'node:fs/promises';
import { createGunzip } from 'node:zlib';
import { pipeline } from 'node:stream/promises';
import { homedir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { Buffer } from 'node:buffer';

/** The `core` release the SDK downloads when no local binary is found. */
export const DEFAULT_CORE_VERSION = '1.0.0';

/** GitHub repository that hosts the released binaries. */
export const CORE_REPO = 'OpenSMTP/core';

/** Where release assets are fetched from; overridable for testing. */
export function downloadBaseUrl(version: string): string {
  const override = process.env.OPENSMTP_DOWNLOAD_BASE;
  if (override) return `${override.replace(/\/$/, '')}`;
  return `https://github.com/${CORE_REPO}/releases/download/v${version}`;
}

/** Map `process.platform` to the release's OS token. */
export function osToken(platform: NodeJS.Platform = process.platform): string {
  switch (platform) {
    case 'win32':
      return 'windows';
    case 'darwin':
      return 'darwin';
    case 'linux':
      return 'linux';
    default:
      throw new Error(`OpenSMTP: unsupported platform "${platform}"`);
  }
}

/** Map `process.arch` to the release's architecture token. */
export function archToken(arch: string = process.arch): string {
  switch (arch) {
    case 'x64':
      return 'amd64';
    case 'arm64':
      return 'arm64';
    default:
      throw new Error(`OpenSMTP: unsupported architecture "${arch}"`);
  }
}

/** The `<os>-<arch>` slug used for bundle folders and cache paths. */
export function platformSlug(
  platform: NodeJS.Platform = process.platform,
  arch: string = process.arch,
): string {
  return `${osToken(platform)}-${archToken(arch)}`;
}

/** The executable's base name, `.exe` on Windows. */
export function binaryName(platform: NodeJS.Platform = process.platform): string {
  return platform === 'win32' ? 'opensmtp.exe' : 'opensmtp';
}

/** The compressed release asset name, e.g. `opensmtp_linux_amd64.gz`. */
export function assetName(
  platform: NodeJS.Platform = process.platform,
  arch: string = process.arch,
): string {
  return `opensmtp_${osToken(platform)}_${archToken(arch)}.gz`;
}

function packageRoot(): string {
  // This file lives at <root>/dist/index.* once bundled, or <root>/src/binary.ts
  // during development. Either way its parent's parent is the package root.
  const here = dirname(fileURLToPath(import.meta.url));
  return dirname(here);
}

/** Directory bundled binaries are shipped in, if present. */
export function bundledBinaryPath(
  root: string = packageRoot(),
  platform: NodeJS.Platform = process.platform,
  arch: string = process.arch,
): string {
  return join(root, 'bin', platformSlug(platform, arch), binaryName(platform));
}

/** Per-user cache directory for downloaded binaries. */
export function cacheDir(platform: NodeJS.Platform = process.platform): string {
  if (process.env.OPENSMTP_CACHE_DIR) return process.env.OPENSMTP_CACHE_DIR;
  if (platform === 'win32') {
    return join(process.env.LOCALAPPDATA ?? join(homedir(), 'AppData', 'Local'), 'opensmtp');
  }
  const xdg = process.env.XDG_CACHE_HOME;
  return join(xdg ?? join(homedir(), '.cache'), 'opensmtp');
}

/** Path a downloaded binary of a given version lands at. */
export function cachedBinaryPath(
  version: string = DEFAULT_CORE_VERSION,
  platform: NodeJS.Platform = process.platform,
  arch: string = process.arch,
): string {
  return join(cacheDir(platform), version, platformSlug(platform, arch), binaryName(platform));
}

async function exists(path: string): Promise<boolean> {
  try {
    const s = await stat(path);
    return s.isFile();
  } catch {
    return false;
  }
}

/** Options accepted by {@link resolveBinary}; every path is injectable for tests. */
export interface ResolveOptions {
  /** Explicit override; when set and present it wins outright. */
  binaryPath?: string;
  version?: string;
  platform?: NodeJS.Platform;
  arch?: string;
  /** When false, never hit the network; throw if nothing local is found. */
  allowDownload?: boolean;
  /** Injectable existence check (tests). */
  fileExists?: (p: string) => Promise<boolean>;
  /** Injectable downloader (tests). Resolves once the file is on disk. */
  downloader?: (dest: string, opts: DownloadOptions) => Promise<void>;
}

/**
 * Resolve a usable path to the engine binary, downloading it if required.
 * Returns the absolute path to an executable file.
 */
export async function resolveBinary(opts: ResolveOptions = {}): Promise<string> {
  const platform = opts.platform ?? process.platform;
  const arch = opts.arch ?? process.arch;
  const version = opts.version ?? DEFAULT_CORE_VERSION;
  const has = opts.fileExists ?? exists;
  const download = opts.downloader ?? downloadBinary;

  const explicit = opts.binaryPath ?? process.env.OPENSMTP_BINARY;
  if (explicit) {
    if (await has(explicit)) return explicit;
    throw new Error(`OpenSMTP: OPENSMTP_BINARY points at "${explicit}" which does not exist`);
  }

  const bundled = bundledBinaryPath(packageRoot(), platform, arch);
  if (await has(bundled)) return bundled;

  const cached = cachedBinaryPath(version, platform, arch);
  if (await has(cached)) return cached;

  if (opts.allowDownload === false) {
    throw new Error(
      `OpenSMTP: no engine binary found for ${platformSlug(platform, arch)} and downloading is disabled. ` +
        `Set OPENSMTP_BINARY or run "npx opensmtp download".`,
    );
  }

  await download(cached, { version, platform, arch });
  return cached;
}

/** Options for a direct download. */
export interface DownloadOptions {
  version?: string;
  platform?: NodeJS.Platform;
  arch?: string;
  /** Called with human-readable progress notes. */
  onProgress?: (message: string) => void;
}

async function fetchChecksums(version: string): Promise<Map<string, string>> {
  const url = `${downloadBaseUrl(version)}/checksums.txt`;
  const res = await fetch(url);
  if (!res.ok) {
    throw new Error(`OpenSMTP: failed to fetch checksums (${res.status}) from ${url}`);
  }
  const text = await res.text();
  const map = new Map<string, string>();
  for (const line of text.split('\n')) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    // Format: "<sha256>  <filename>"
    const match = trimmed.match(/^([0-9a-fA-F]{64})\s+\*?(.+)$/);
    if (match && match[1] && match[2]) {
      map.set(match[2].trim(), match[1].toLowerCase());
    }
  }
  return map;
}

/**
 * Download, verify, and decompress the engine binary into `dest`.
 * The compressed asset's SHA-256 is checked against the release checksums file
 * before it is decompressed and written; a mismatch aborts without installing.
 */
export async function downloadBinary(dest: string, opts: DownloadOptions = {}): Promise<void> {
  const platform = opts.platform ?? process.platform;
  const arch = opts.arch ?? process.arch;
  const version = opts.version ?? DEFAULT_CORE_VERSION;
  const progress = opts.onProgress ?? (() => {});

  const asset = assetName(platform, arch);
  const base = downloadBaseUrl(version);
  const assetUrl = `${base}/${asset}`;

  progress(`Downloading ${asset} (v${version})...`);
  const res = await fetch(assetUrl);
  if (!res.ok || !res.body) {
    throw new Error(`OpenSMTP: download failed (${res.status}) from ${assetUrl}`);
  }
  const compressed = Buffer.from(await res.arrayBuffer());

  progress('Verifying checksum...');
  const checksums = await fetchChecksums(version);
  const expected = checksums.get(asset);
  if (!expected) {
    throw new Error(`OpenSMTP: no checksum published for ${asset} in v${version}`);
  }
  const actual = createHash('sha256').update(compressed).digest('hex');
  if (actual !== expected) {
    throw new Error(
      `OpenSMTP: checksum mismatch for ${asset}\n  expected ${expected}\n  actual   ${actual}`,
    );
  }

  progress('Decompressing...');
  await mkdir(dirname(dest), { recursive: true });
  const tmp = join(dirname(dest), `.${binaryName(platform)}.${process.pid}.tmp`);
  try {
    const { Readable } = await import('node:stream');
    await pipeline(
      Readable.from(compressed),
      createGunzip(),
      createWriteStream(tmp, { mode: 0o755 }),
    );
    await chmod(tmp, 0o755);
    await rename(tmp, dest);
  } catch (err) {
    await unlink(tmp).catch(() => {});
    throw err;
  }
  progress(`Installed engine to ${dest}`);
}
