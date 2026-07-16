"""Process lifecycle: handshake parsing, failure surfacing, cleanup."""

from __future__ import annotations

import os
from pathlib import Path

import pytest
from opensmtp.errors import HandshakeError
from opensmtp.process import EngineProcess, _emit_log_line, _parse_port


def test_parse_port_valid() -> None:
    assert _parse_port("54321") == 54321
    assert _parse_port(" 8080 ") == 8080


def test_parse_port_invalid() -> None:
    with pytest.raises(HandshakeError):
        _parse_port("not-a-port")
    with pytest.raises(HandshakeError):
        _parse_port("70000")


def test_handshake_success(stub_binary: Path) -> None:
    env = dict(os.environ)
    env["STUB_TOKEN"] = "abc123"
    proc = EngineProcess(stub_binary, env=env).start()
    try:
        assert proc.port > 0
        assert proc.token == "abc123"
    finally:
        proc.close()
    assert proc.returncode is not None


def test_handshake_timeout_surfaces_error(stub_binary: Path) -> None:
    env = dict(os.environ)
    env["STUB_NO_HANDSHAKE"] = "1"
    proc = EngineProcess(stub_binary, env=env, handshake_timeout=0.5)
    with pytest.raises(HandshakeError, match="handshake"):
        proc.start()
    proc.close()


def test_crash_before_handshake_surfaces_stderr(tmp_path: Path) -> None:
    # A "binary" that prints to stderr and exits non-zero before any handshake.
    script = tmp_path / "crasher.sh"
    script.write_text("#!/bin/sh\necho 'boom: bad config' >&2\nexit 3\n")
    script.chmod(0o755)
    proc = EngineProcess(script, handshake_timeout=5.0)
    with pytest.raises(HandshakeError) as info:
        proc.start()
    assert "boom: bad config" in str(info.value)
    proc.close()


def test_missing_binary_surfaces_error(tmp_path: Path) -> None:
    proc = EngineProcess(tmp_path / "does-not-exist")
    with pytest.raises(HandshakeError):
        proc.start()


def test_close_is_idempotent(stub_binary: Path) -> None:
    env = dict(os.environ)
    env["STUB_TOKEN"] = "abc"
    proc = EngineProcess(stub_binary, env=env).start()
    proc.close()
    proc.close()  # must not raise


def test_log_line_emission(caplog: pytest.LogCaptureFixture) -> None:
    import logging

    with caplog.at_level(logging.WARNING, logger="opensmtp.engine"):
        _emit_log_line('{"level":"warn","event":"slow"}')
    assert any("slow" in rec.message for rec in caplog.records)
