#!/usr/bin/env node
// Thin launcher for the `opensmtp` CLI. All logic lives in the built package so
// the command and the library never drift apart.

import { runCli } from '../dist/index.js';

runCli(process.argv.slice(2))
  .then((code) => process.exit(code))
  .catch((err) => {
    process.stderr.write(`${err && err.message ? err.message : err}\n`);
    process.exit(1);
  });
