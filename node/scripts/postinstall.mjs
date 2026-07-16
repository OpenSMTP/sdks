#!/usr/bin/env node
// Best-effort binary provisioning after `npm install`.
//
// This never fails the install: a mail SDK that bricks `npm install` when the
// network hiccups is worse than one that fetches the engine lazily on first
// send. Opt out entirely with OPENSMTP_SKIP_DOWNLOAD=1.

if (process.env.OPENSMTP_SKIP_DOWNLOAD) {
  process.exit(0);
}

// Skip in CI-style environments that set this themselves, and when a binary is
// already pinned via OPENSMTP_BINARY.
if (process.env.OPENSMTP_BINARY) {
  process.exit(0);
}

try {
  const mod = await import('../dist/index.js');
  const { resolveBinary, cachedBinaryPath, downloadBinary } = mod;

  // If resolution already finds a bundled or cached binary, we're done.
  try {
    await resolveBinary({ allowDownload: false });
    process.exit(0);
  } catch {
    // Fall through to download.
  }

  const dest = cachedBinaryPath();
  await downloadBinary(dest, {
    onProgress: (m) => process.stdout.write(`opensmtp: ${m}\n`),
  });
} catch (err) {
  process.stdout.write(
    `opensmtp: engine not fetched during install (${
      err && err.message ? err.message : err
    }).\n` + 'opensmtp: it will download automatically on first use, or run "npx opensmtp download".\n',
  );
}

process.exit(0);
