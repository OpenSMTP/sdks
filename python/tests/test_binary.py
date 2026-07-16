"""Binary resolution: order of precedence, platform detection, verified download."""

from __future__ import annotations

import hashlib
from pathlib import Path
from typing import Dict

import pytest
from opensmtp import binary
from opensmtp.errors import BinaryError


def test_detect_platform_known(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(binary.platform, "system", lambda: "Linux")
    monkeypatch.setattr(binary.platform, "machine", lambda: "x86_64")
    assert binary.detect_platform() == "linux-amd64"


def test_detect_platform_arm(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(binary.platform, "system", lambda: "Darwin")
    monkeypatch.setattr(binary.platform, "machine", lambda: "arm64")
    assert binary.detect_platform() == "darwin-arm64"


def test_detect_platform_unsupported(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(binary.platform, "system", lambda: "Plan9")
    monkeypatch.setattr(binary.platform, "machine", lambda: "sparc")
    with pytest.raises(BinaryError):
        binary.detect_platform()


def test_binary_filename_windows() -> None:
    assert binary.binary_filename("windows-amd64") == "opensmtp.exe"
    assert binary.binary_filename("linux-amd64") == "opensmtp"


def test_resolution_prefers_env_override(tmp_path: Path) -> None:
    fake = tmp_path / "myengine"
    fake.write_text("#!/bin/sh\n")
    env = {"OPENSMTP_BINARY": str(fake)}
    assert binary.resolve_binary(env=env, allow_download=False) == fake


def test_resolution_env_override_missing_file(tmp_path: Path) -> None:
    env = {"OPENSMTP_BINARY": str(tmp_path / "nope")}
    with pytest.raises(BinaryError):
        binary.resolve_binary(env=env, allow_download=False)


def test_resolution_prefers_bundled_over_download(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(binary, "detect_platform", lambda: "linux-amd64")
    root = tmp_path / "pkg"
    bundled = root / "_bin" / "linux-amd64" / "opensmtp"
    bundled.parent.mkdir(parents=True)
    bundled.write_text("#!/bin/sh\n")

    def _should_not_download(**_: object) -> Path:
        raise AssertionError("download must not run when a bundled binary exists")

    resolved = binary.resolve_binary(
        env={},
        package_root=root,
        downloader=_should_not_download,
    )
    assert resolved == bundled


def test_resolution_falls_back_to_download(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(binary, "detect_platform", lambda: "linux-amd64")
    sentinel = tmp_path / "downloaded"
    sentinel.write_text("#!/bin/sh\n")
    calls = []

    def _downloader(**kwargs: object) -> Path:
        calls.append(kwargs)
        return sentinel

    resolved = binary.resolve_binary(
        env={"XDG_CACHE_HOME": str(tmp_path / "cache")},
        package_root=tmp_path / "empty-pkg",
        downloader=_downloader,
    )
    assert resolved == sentinel
    assert len(calls) == 1


def test_resolution_uses_warm_cache(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(binary, "detect_platform", lambda: "linux-amd64")
    cache_root = tmp_path / "cache"
    cached = cache_root / "opensmtp" / binary.DEFAULT_CORE_VERSION / "linux-amd64" / "opensmtp"
    cached.parent.mkdir(parents=True)
    cached.write_text("#!/bin/sh\n")

    def _should_not_download(**_: object) -> Path:
        raise AssertionError("download must not run when the cache is warm")

    resolved = binary.resolve_binary(
        env={"XDG_CACHE_HOME": str(cache_root)},
        package_root=tmp_path / "empty-pkg",
        downloader=_should_not_download,
    )
    assert resolved == cached


def test_resolution_download_disabled(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(binary, "detect_platform", lambda: "linux-amd64")
    with pytest.raises(BinaryError):
        binary.resolve_binary(
            env={"XDG_CACHE_HOME": str(tmp_path)},
            package_root=tmp_path / "empty-pkg",
            allow_download=False,
        )


def test_download_verifies_checksum(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(binary, "detect_platform", lambda: "linux-amd64")
    payload = b"\x7fELF fake engine"
    digest = hashlib.sha256(payload).hexdigest()
    files: Dict[str, bytes] = {
        "checksums.txt": f"{digest}  opensmtp-linux-amd64\n".encode(),
        "opensmtp-linux-amd64": payload,
    }

    def _fetch(url: str) -> bytes:
        return files[url.rsplit("/", 1)[-1]]

    target = binary.download_binary(
        version="1.0.0",
        env={"XDG_CACHE_HOME": str(tmp_path)},
        fetch=_fetch,
    )
    assert target.read_bytes() == payload


def test_download_rejects_bad_checksum(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(binary, "detect_platform", lambda: "linux-amd64")
    files: Dict[str, bytes] = {
        "checksums.txt": b"deadbeef  opensmtp-linux-amd64\n",
        "opensmtp-linux-amd64": b"real bytes",
    }

    def _fetch(url: str) -> bytes:
        return files[url.rsplit("/", 1)[-1]]

    with pytest.raises(BinaryError, match="checksum mismatch"):
        binary.download_binary(version="1.0.0", env={"XDG_CACHE_HOME": str(tmp_path)}, fetch=_fetch)


def test_download_missing_checksum_entry(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(binary, "detect_platform", lambda: "linux-amd64")
    files: Dict[str, bytes] = {
        "checksums.txt": b"abc  some-other-file\n",
        "opensmtp-linux-amd64": b"bytes",
    }

    def _fetch(url: str) -> bytes:
        return files[url.rsplit("/", 1)[-1]]

    with pytest.raises(BinaryError, match="no checksum"):
        binary.download_binary(version="1.0.0", env={"XDG_CACHE_HOME": str(tmp_path)}, fetch=_fetch)
