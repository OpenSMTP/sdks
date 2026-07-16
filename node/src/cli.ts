/**
 * The `opensmtp` command-line entry point (invoked via `npx opensmtp ...`).
 * Small on purpose: its whole job is to make the engine binary available.
 */

import {
  cachedBinaryPath,
  DEFAULT_CORE_VERSION,
  downloadBinary,
  platformSlug,
  resolveBinary,
} from './binary.js';

const HELP = `opensmtp - the universal local mail engine

Usage:
  npx opensmtp <command>

Commands:
  download        Download the engine binary for this platform into the cache.
  which           Print the resolved path to the engine binary.
  version         Print the SDK's target engine version.
  help            Show this message.

Environment:
  OPENSMTP_BINARY         Use this exact binary, skip resolution.
  OPENSMTP_SKIP_DOWNLOAD  Skip the automatic download (postinstall honours this).
  OPENSMTP_CACHE_DIR      Override the download cache directory.
`;

async function cmdDownload(): Promise<number> {
  const dest = cachedBinaryPath();
  process.stdout.write(`Target: ${dest}\n`);
  await downloadBinary(dest, {
    onProgress: (m) => process.stdout.write(`${m}\n`),
  });
  return 0;
}

async function cmdWhich(): Promise<number> {
  try {
    const path = await resolveBinary({ allowDownload: false });
    process.stdout.write(`${path}\n`);
    return 0;
  } catch (err) {
    process.stderr.write(`${(err as Error).message}\n`);
    return 1;
  }
}

/** Run the CLI with the given argv (already sliced past `node script`). */
export async function runCli(argv: string[]): Promise<number> {
  const command = argv[0] ?? 'help';
  switch (command) {
    case 'download':
      return cmdDownload();
    case 'which':
      return cmdWhich();
    case 'version':
      process.stdout.write(
        `engine v${DEFAULT_CORE_VERSION} (${platformSlug()})\n`,
      );
      return 0;
    case 'help':
    case '--help':
    case '-h':
      process.stdout.write(HELP);
      return 0;
    default:
      process.stderr.write(`Unknown command: ${command}\n\n${HELP}`);
      return 1;
  }
}
