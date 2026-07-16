"""Spawning the engine and managing its lifecycle.

The protocol is exact about two things and this module exists to honour both:

* the binary prints ``READY_ON_PORT`` then ``READY_TOKEN`` on stdout, and
* whoever reads that stdout **must keep draining it**, or the OS pipe buffer fills and
  deadlocks the engine mid-send.

So the handshake is read synchronously at startup, then a daemon thread takes over the
pipe for the process's lifetime and forwards every structured log line to Python's
:mod:`logging`.
"""

from __future__ import annotations

import atexit
import contextlib
import logging
import os
import queue
import signal
import subprocess
import threading
import time
import weakref
from pathlib import Path
from typing import IO, Dict, List, Optional

from .errors import HandshakeError

__all__ = ["EngineProcess"]

logger = logging.getLogger("opensmtp.engine")

_READY_PORT_PREFIX = "READY_ON_PORT:"
_READY_TOKEN_PREFIX = "READY_TOKEN:"  # noqa: S105 - a handshake marker, not a secret

# Live processes, cleaned up at interpreter exit so a forgotten .close() never leaks
# a child. WeakSet lets a properly-closed process be garbage collected normally.
_live: "weakref.WeakSet[EngineProcess]" = weakref.WeakSet()


def _cleanup_all() -> None:
    for proc in list(_live):
        with contextlib.suppress(Exception):
            proc.close()


atexit.register(_cleanup_all)


class EngineProcess:
    """A running engine subprocess with a parsed handshake.

    Attributes:
        port: The loopback TCP port the engine's HTTP server bound to.
        token: The bearer token to authenticate every API request with.
    """

    def __init__(
        self,
        binary_path: Path,
        *,
        env: Optional[Dict[str, str]] = None,
        handshake_timeout: float = 15.0,
        shutdown_timeout: float = 10.0,
        args: Optional[List[str]] = None,
    ) -> None:
        self._binary_path = binary_path
        self._env = env
        self._handshake_timeout = handshake_timeout
        self._shutdown_timeout = shutdown_timeout
        self._args = args or []
        self._proc: Optional[subprocess.Popen[str]] = None
        self._reader_thread: Optional[threading.Thread] = None
        self._lines: "queue.Queue[Optional[str]]" = queue.Queue()
        self._handshake_done = threading.Event()
        self._closed = False
        self.port: int = 0
        self.token: str = ""

    def start(self) -> "EngineProcess":
        """Spawn the process and block until the handshake completes."""

        argv = [str(self._binary_path), *self._args]
        try:
            self._proc = subprocess.Popen(
                argv,
                stdin=subprocess.PIPE,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                env=self._env,
                text=True,
                bufsize=1,
            )
        except OSError as exc:
            raise HandshakeError(
                f"could not start engine at {self._binary_path}: {exc}",
                code=None,
            ) from exc

        # One reader thread owns stdout for the process's whole life. It feeds the
        # handshake below, then keeps draining -- the protocol warns that a stalled
        # reader fills the pipe buffer and deadlocks the engine mid-send.
        self._start_reader()
        self._await_handshake()
        _live.add(self)
        return self

    # -- handshake -------------------------------------------------------------

    def _start_reader(self) -> None:
        assert self._proc is not None
        self._reader_thread = threading.Thread(
            target=self._read_stdout,
            args=(self._proc.stdout,),
            name="opensmtp-log-drain",
            daemon=True,
        )
        self._reader_thread.start()

    def _read_stdout(self, stdout: Optional[IO[str]]) -> None:
        if stdout is None:
            self._lines.put(None)
            return
        try:
            for raw in stdout:
                line = raw.rstrip("\r\n")
                if self._handshake_done.is_set():
                    _emit_log_line(line)
                else:
                    self._lines.put(line)
        except (OSError, ValueError):
            pass
        finally:
            # Sentinel: EOF reached, so the handshake wait does not block forever.
            self._lines.put(None)

    def _await_handshake(self) -> None:
        port: Optional[int] = None
        token: Optional[str] = None
        deadline = time.monotonic() + self._handshake_timeout

        while port is None or token is None:
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise HandshakeError(
                    "engine did not complete its handshake within "
                    f"{self._handshake_timeout:g}s" + self._exit_detail(),
                    code=None,
                )
            try:
                line = self._lines.get(timeout=remaining)
            except queue.Empty:
                raise HandshakeError(
                    "engine did not complete its handshake within "
                    f"{self._handshake_timeout:g}s" + self._exit_detail(),
                    code=None,
                ) from None
            if line is None:
                # EOF before the handshake: the process died. Surface its stderr.
                raise HandshakeError(
                    "engine exited before completing its handshake" + self._exit_detail(),
                    code=None,
                )
            if line.startswith(_READY_PORT_PREFIX):
                port = _parse_port(line[len(_READY_PORT_PREFIX) :])
            elif line.startswith(_READY_TOKEN_PREFIX):
                token = line[len(_READY_TOKEN_PREFIX) :].strip()
            else:
                # Pre-handshake noise (e.g. a startup warning). Log and move on.
                _emit_log_line(line)

        self.port = port
        self.token = token
        self._handshake_done.set()
        # Emit anything the reader queued between the token line and this point.
        self._flush_queued_logs()

    def _flush_queued_logs(self) -> None:
        while True:
            try:
                leftover = self._lines.get_nowait()
            except queue.Empty:
                return
            if leftover is None:
                return
            _emit_log_line(leftover)

    def _exit_detail(self) -> str:
        """A stderr snippet for handshake failures -- never a silent refusal."""

        if self._proc is None:
            return ""
        code = self._proc.poll()
        if code is None:
            # It may be mid-exit (we just saw its stdout EOF). Give it a moment to
            # be reaped; if it is genuinely still running, we leave stderr alone.
            try:
                code = self._proc.wait(timeout=1.0)
            except subprocess.TimeoutExpired:
                code = None
        stderr = ""
        # Only read stderr once the process has exited -- reading a live child's
        # stderr pipe blocks until EOF, which would defeat the handshake timeout.
        if code is not None and self._proc.stderr is not None:
            try:
                stderr = self._proc.stderr.read() or ""
            except (OSError, ValueError):
                stderr = ""
        detail = ""
        if code is not None:
            detail += f" (exit code {code})"
        if stderr.strip():
            detail += f"\n--- engine stderr ---\n{stderr.strip()}"
        return detail

    # -- shutdown --------------------------------------------------------------

    @property
    def returncode(self) -> Optional[int]:
        return self._proc.poll() if self._proc is not None else None

    def close(self) -> None:
        """Stop the engine: SIGTERM, wait to drain, then SIGKILL as a last resort."""

        if self._closed:
            return
        self._closed = True
        proc = self._proc
        if proc is None:
            return

        if proc.poll() is None:
            # Closing stdin is the portable shutdown signal (Windows has no SIGTERM);
            # SIGTERM is sent alongside it on POSIX.
            try:
                if proc.stdin is not None:
                    proc.stdin.close()
            except (OSError, ValueError):
                pass
            if os.name == "posix":
                try:
                    proc.send_signal(signal.SIGTERM)
                except (ProcessLookupError, OSError):
                    pass
            try:
                proc.wait(timeout=self._shutdown_timeout)
            except subprocess.TimeoutExpired:
                proc.kill()
                try:
                    proc.wait(timeout=5.0)
                except subprocess.TimeoutExpired:
                    pass

        if self._reader_thread is not None:
            self._reader_thread.join(timeout=2.0)
        for stream in (proc.stdout, proc.stderr):
            if stream is not None:
                try:
                    stream.close()
                except (OSError, ValueError):
                    pass
        _live.discard(self)


def _parse_port(value: str) -> int:
    try:
        port = int(value.strip())
    except ValueError as exc:
        raise HandshakeError(
            f"engine announced an unparseable port: {value!r}",
            code=None,
        ) from exc
    if not (0 < port < 65536):
        raise HandshakeError(f"engine announced an out-of-range port: {port}", code=None)
    return port


# Engine log levels (protocol section 7) mapped onto Python's.
_LEVELS = {
    "debug": logging.DEBUG,
    "info": logging.INFO,
    "warn": logging.WARNING,
    "warning": logging.WARNING,
    "error": logging.ERROR,
}


def _emit_log_line(line: str) -> None:
    """Forward one engine stdout line to Python logging, keeping its own level."""

    if not line.strip():
        return
    level = logging.INFO
    lowered = line.lower()
    for name, value in _LEVELS.items():
        if f'"level":"{name}"' in lowered or f'"level": "{name}"' in lowered:
            level = value
            break
    logger.log(level, "%s", line)
