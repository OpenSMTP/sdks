"""The :class:`Job` handle for asynchronous (spooled) sends."""

from __future__ import annotations

import time
from typing import TYPE_CHECKING, Any, Dict, List, Optional

if TYPE_CHECKING:  # avoid a runtime import cycle with client.py
    from .client import OpenSMTP

__all__ = ["Job", "TERMINAL_STATES"]

#: States a job never leaves once reached.
TERMINAL_STATES = frozenset({"sent", "failed", "cancelled"})


class Job:
    """A spooled send. Refresh it with :meth:`reload` or block on :meth:`wait`.

    Attributes:
        job_id: The engine's ULID for this job.
        status: One of ``queued`` / ``sending`` / ``sent`` / ``failed`` / ``deferred``.
        message_id: The message's RFC 5322 ``Message-ID`` (stable across retries).
        attempts: How many delivery attempts have been made so far.
        next_attempt_at: ISO timestamp of the next retry, when deferred.
        result: The final success payload once ``status == "sent"``.
        error: The final error payload once ``status == "failed"``.
    """

    def __init__(self, client: "OpenSMTP", data: Dict[str, Any]) -> None:
        self._client = client
        self._update(data)

    def _update(self, data: Dict[str, Any]) -> None:
        self.raw: Dict[str, Any] = data
        self.job_id: str = data.get("job_id", "")
        self.status: str = data.get("status", "")
        self.message_id: Optional[str] = data.get("message_id")
        self.attempts: int = int(data.get("attempts", 0))
        self.next_attempt_at: Optional[str] = data.get("next_attempt_at")
        self.result: Optional[Dict[str, Any]] = data.get("result")
        self.error: Optional[Dict[str, Any]] = data.get("error")

    @property
    def is_terminal(self) -> bool:
        """Whether the job has reached a state it will not leave."""

        return self.status in TERMINAL_STATES

    @property
    def succeeded(self) -> bool:
        return self.status == "sent"

    def reload(self) -> "Job":
        """Fetch the latest state from the engine and update this handle in place."""

        fresh = self._client.job(self.job_id)
        self._update(fresh.raw)
        return self

    def cancel(self) -> bool:
        """Cancel this job if it has not yet been handed to a remote server."""

        return self._client.cancel(self.job_id)

    def wait(
        self,
        *,
        timeout: Optional[float] = None,
        poll_interval: float = 1.0,
    ) -> "Job":
        """Poll until the job reaches a terminal state or ``timeout`` elapses.

        Raises:
            TimeoutError: if ``timeout`` passes before the job settles. (This is the
                Python builtin, signalling the *wait* gave up -- not an engine error.)
        """

        deadline = None if timeout is None else time.monotonic() + timeout
        while not self.is_terminal:
            if deadline is not None and time.monotonic() >= deadline:
                raise TimeoutError(
                    f"job {self.job_id} did not settle within {timeout:g}s "
                    f"(last status: {self.status})"
                )
            time.sleep(poll_interval)
            self.reload()
        return self

    def __repr__(self) -> str:
        return f"Job(job_id={self.job_id!r}, status={self.status!r})"


def jobs_from_list(client: "OpenSMTP", data: Any) -> List[Job]:
    """Build :class:`Job` handles from a ``/v1/jobs`` list response."""

    items: Any = data.get("jobs", data) if isinstance(data, dict) else data
    if not isinstance(items, list):
        return []
    return [Job(client, item) for item in items if isinstance(item, dict)]
