"""Locating (and, if need be, downloading) the engine binary.

Resolution order, highest priority first:

1. ``OPENSMTP_BINARY`` -- an explicit path the caller set. Trusted as-is.
2. A copy bundled inside the installed wheel under ``opensmtp/_bin/<os>-<arch>/``.
3. A download from the ``OpenSMTP/core`` GitHub releases into a per-user cache
   directory, its SHA-256 checked against the release's published checksum.

The download step is skippable in CI and Docker builds by pre-fetching with
``python -m opensmtp download``; a warm cache turns the first-run download into a
no-op.
"""

from __future__ import annotations

import hashlib
import os
import platform
import stat
import sys
import urllib.request
from pathlib import Path
from typing import Callable, Dict, Optional

from .errors import BinaryError

__all__ = [
    "detect_platform",
    "binary_filename",
    "cache_dir",
    "bundled_path",
    "resolve_binary",
    "download_binary",
    "DEFAULT_CORE_VERSION",
    "RELEASES_BASE_URL",
]

#: The engine release the SDK downloads when nothing is bundled or cached. Pinned so
#: an SDK build always pulls a known-good engine; override with ``OPENSMTP_CORE_VERSION``.
DEFAULT_CORE_VERSION = "1.0.0"

#: GitHub releases for the core engine. Assets are named ``opensmtp-<os>-<arch>[.exe]``
#: with a sibling ``checksums.txt`` mapping each asset to its SHA-256.
RELEASES_BASE_URL = "https://github.com/OpenSMTP/core/releases/download"

_OS_ALIASES = {
    "linux": "linux",
    "darwin": "darwin",
    "windows": "windows",
}

_ARCH_ALIASES = {
    "x86_64": "amd64",
    "amd64": "amd64",
    "aarch64": "arm64",
    "arm64": "arm64",
}


def detect_platform() -> str:
    """Return the ``<os>-<arch>`` slug for the host (e.g. ``"linux-amd64"``)."""

    raw_os = platform.system().lower()
    raw_arch = platform.machine().lower()
    os_name = _OS_ALIASES.get(raw_os)
    arch = _ARCH_ALIASES.get(raw_arch)
    if os_name is None or arch is None:
        raise BinaryError(
            f"unsupported platform {platform.system()}/{platform.machine()}; "
            "set OPENSMTP_BINARY to a compatible engine build",
            code=None,
        )
    return f"{os_name}-{arch}"


def binary_filename(slug: Optional[str] = None) -> str:
    """The engine's executable name on this platform (``opensmtp`` / ``.exe``)."""

    slug = slug or detect_platform()
    return "opensmtp.exe" if slug.startswith("windows") else "opensmtp"


def cache_dir(version: str, env: Optional[Dict[str, str]] = None) -> Path:
    """Per-user cache location for a downloaded engine of a given ``version``."""

    env = dict(os.environ) if env is None else env
    base: Path
    if sys.platform == "win32":
        root = env.get("LOCALAPPDATA")
        base = Path(root) if root else Path.home() / "AppData" / "Local"
    elif sys.platform == "darwin":
        base = Path.home() / "Library" / "Caches"
    else:
        root = env.get("XDG_CACHE_HOME")
        base = Path(root) if root else Path.home() / ".cache"
    return base / "opensmtp" / version


def bundled_path(package_root: Optional[Path] = None, slug: Optional[str] = None) -> Optional[Path]:
    """Path to a binary bundled inside the wheel, if one exists for this platform."""

    package_root = package_root or Path(__file__).resolve().parent
    slug = slug or detect_platform()
    candidate = package_root / "_bin" / slug / binary_filename(slug)
    return candidate if candidate.is_file() else None


def _make_executable(path: Path) -> None:
    if os.name == "posix":
        mode = path.stat().st_mode
        path.chmod(mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)


def resolve_binary(
    *,
    version: Optional[str] = None,
    env: Optional[Dict[str, str]] = None,
    package_root: Optional[Path] = None,
    downloader: Optional[Callable[..., Path]] = None,
    allow_download: bool = True,
) -> Path:
    """Locate the engine, downloading it as a last resort.

    Args:
        version: Engine version to resolve. Defaults to ``OPENSMTP_CORE_VERSION`` or
            :data:`DEFAULT_CORE_VERSION`.
        env: Environment mapping to read overrides from (defaults to ``os.environ``).
        package_root: Root of the installed package, for locating bundled binaries.
        downloader: Injection point for the download step, used by tests.
        allow_download: When ``False``, raise instead of reaching the network.

    Returns:
        An absolute path to an executable engine binary.
    """

    env = dict(os.environ) if env is None else env
    version = version or env.get("OPENSMTP_CORE_VERSION") or DEFAULT_CORE_VERSION

    # 1. Explicit override.
    override = env.get("OPENSMTP_BINARY")
    if override:
        path = Path(override).expanduser()
        if not path.is_file():
            raise BinaryError(
                f"OPENSMTP_BINARY points at {path}, which is not a file",
                code=None,
            )
        return path

    # 2. Bundled in the wheel.
    bundled = bundled_path(package_root=package_root)
    if bundled is not None:
        return bundled

    # 3. Already downloaded on a previous run.
    slug = detect_platform()
    cached = cache_dir(version, env) / slug / binary_filename(slug)
    if cached.is_file():
        return cached

    # 4. Download it now.
    if not allow_download:
        raise BinaryError(
            "no engine binary found and downloads are disabled; run "
            "'python -m opensmtp download' or set OPENSMTP_BINARY",
            code=None,
        )
    download = downloader or download_binary
    return download(version=version, env=env)


def _expected_checksum(checksums_text: str, asset: str) -> Optional[str]:
    """Pull the SHA-256 for ``asset`` out of a ``sha256  filename`` listing."""

    for line in checksums_text.splitlines():
        parts = line.split()
        if len(parts) == 2 and parts[1].lstrip("*") == asset:
            return parts[0].lower()
    return None


def _fetch(url: str) -> bytes:
    with urllib.request.urlopen(url) as response:  # noqa: S310 - fixed https base
        data: bytes = response.read()
        return data


def download_binary(
    *,
    version: str,
    env: Optional[Dict[str, str]] = None,
    fetch: Callable[[str], bytes] = _fetch,
) -> Path:
    """Download and verify the engine for this host, returning the cached path.

    The asset's SHA-256 is checked against the release's ``checksums.txt`` before the
    file is made executable. A checksum mismatch aborts rather than running an
    unverified binary.
    """

    env = dict(os.environ) if env is None else env
    slug = detect_platform()
    asset = f"opensmtp-{slug}"
    if slug.startswith("windows"):
        asset += ".exe"

    base = env.get("OPENSMTP_RELEASES_URL", RELEASES_BASE_URL).rstrip("/")
    asset_url = f"{base}/v{version}/{asset}"
    checksums_url = f"{base}/v{version}/checksums.txt"

    try:
        checksums_text = _fetch_text(checksums_url, fetch)
        payload = fetch(asset_url)
    except Exception as exc:
        raise BinaryError(
            f"failed to download engine {version} for {slug}: {exc}",
            code=None,
        ) from exc

    expected = _expected_checksum(checksums_text, asset)
    if expected is None:
        raise BinaryError(
            f"no checksum published for {asset} in release v{version}",
            code=None,
        )
    actual = hashlib.sha256(payload).hexdigest()
    if actual != expected:
        raise BinaryError(
            f"checksum mismatch for {asset}: expected {expected}, got {actual}",
            code=None,
        )

    target_dir = cache_dir(version, env) / slug
    target_dir.mkdir(parents=True, exist_ok=True)
    target = target_dir / binary_filename(slug)
    tmp = target.with_suffix(target.suffix + ".tmp")
    tmp.write_bytes(payload)
    _make_executable(tmp)
    os.replace(tmp, target)
    return target


def _fetch_text(url: str, fetch: Callable[[str], bytes]) -> str:
    return fetch(url).decode("utf-8")
