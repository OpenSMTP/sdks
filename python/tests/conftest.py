"""Shared fixtures: a spawnable stub engine and a live client wired to it."""

from __future__ import annotations

import os
import stat
import sys
from pathlib import Path
from typing import Iterator

import pytest
from opensmtp import OpenSMTP

STUB = Path(__file__).parent / "stub_engine.py"


@pytest.fixture(scope="session")
def stub_binary() -> Path:
    """Path to an executable launcher that runs the stub engine.

    ``OPENSMTP_BINARY`` is spawned as a bare argv, so the launcher wraps the stub in
    the current interpreter -- no reliance on a ``python3`` on PATH or a shebang.
    """

    launcher = STUB.parent / "stub_launcher"
    launcher.write_text(
        f'#!/bin/sh\nexec "{sys.executable}" "{STUB}" "$@"\n',
        encoding="utf-8",
    )
    launcher.chmod(launcher.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
    return launcher


@pytest.fixture
def make_client(stub_binary: Path, tmp_path: Path):  # type: ignore[no-untyped-def]
    """Factory that builds a started client against the stub with extra kwargs."""

    created = []

    def _factory(**kwargs: object) -> OpenSMTP:
        env = dict(os.environ)
        env["STUB_TOKEN"] = "test-token-0123456789abcdef"
        client = OpenSMTP(
            binary_path=str(stub_binary),
            env=env,
            default_from="noreply@example.com",
            **kwargs,  # type: ignore[arg-type]
        )
        created.append(client)
        return client

    yield _factory

    for client in created:
        client.close()


@pytest.fixture
def client(make_client) -> Iterator[OpenSMTP]:  # type: ignore[no-untyped-def]
    """A single started client for the common case."""

    instance = make_client()
    yield instance
    instance.close()
