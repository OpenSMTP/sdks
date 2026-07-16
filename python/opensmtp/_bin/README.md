# Bundled engine binaries

This directory holds the platform-specific engine executables that ship inside the
wheel, laid out as:

```
_bin/<os>-<arch>/opensmtp        (linux-amd64, linux-arm64, darwin-amd64, darwin-arm64)
_bin/<os>-<arch>/opensmtp.exe    (windows-amd64, windows-arm64)
```

The release build populates these paths before packaging. When a platform is missing
from the wheel, the SDK downloads a checksum-verified engine from the `OpenSMTP/core`
GitHub releases on first use (or ahead of time via `python -m opensmtp download`).
