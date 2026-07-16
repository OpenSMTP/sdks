"""The loopback HTTP client that talks to the engine's local API.

Standard library only -- :mod:`http.client` and :mod:`json`. No third-party HTTP
dependency ships with this SDK, so a ``pip install opensmtp`` pulls in nothing else.
"""

from __future__ import annotations

import http.client
import json
import socket
from typing import Any, Dict, NoReturn, Optional

from .errors import (
    OpenSMTPError,
    PartialDeliveryError,
    exception_for_code,
)

__all__ = ["Transport"]

JSONDict = Dict[str, Any]


class Transport:
    """Issues authenticated JSON requests to ``127.0.0.1:<port>``.

    A fresh :class:`http.client.HTTPConnection` is used per request so the client is
    safe to share across threads -- callers polling jobs on one thread while sending
    on another do not need to coordinate a shared socket.
    """

    def __init__(
        self,
        host: str,
        port: int,
        token: str,
        *,
        timeout: float = 60.0,
    ) -> None:
        self.host = host
        self.port = port
        self.token = token
        self.timeout = timeout

    def request(
        self,
        method: str,
        path: str,
        *,
        body: Optional[JSONDict] = None,
        auth: bool = True,
    ) -> JSONDict:
        """Send one request and return the decoded body, or raise a typed error."""

        payload: Optional[bytes] = None
        headers: Dict[str, str] = {"Accept": "application/json"}
        if body is not None:
            payload = json.dumps(body).encode("utf-8")
            headers["Content-Type"] = "application/json"
            headers["Content-Length"] = str(len(payload))
        if auth:
            headers["Authorization"] = f"Bearer {self.token}"

        conn = http.client.HTTPConnection(self.host, self.port, timeout=self.timeout)
        try:
            conn.request(method, path, body=payload, headers=headers)
            response = conn.getresponse()
            status = response.status
            raw = response.read()
        except (OSError, socket.timeout, http.client.HTTPException) as exc:
            # The local socket died -- distinct from any SMTP-level failure. Surface
            # it as a base error rather than mislabelling it a delivery problem.
            raise OpenSMTPError(
                f"local API request to {self.host}:{self.port}{path} failed: {exc}",
                code=None,
            ) from exc
        finally:
            conn.close()

        return _decode(status, raw)


def _decode(status: int, raw: bytes) -> JSONDict:
    """Decode a response body and raise the mapped exception on failure."""

    data: JSONDict
    if raw:
        try:
            parsed = json.loads(raw)
        except json.JSONDecodeError as exc:
            raise OpenSMTPError(
                f"engine returned status {status} with an undecodable body",
                code=None,
                http_status=status,
            ) from exc
        data = parsed if isinstance(parsed, dict) else {"value": parsed}
    else:
        data = {}

    # A 2xx that is not a partial delivery is a plain success.
    if 200 <= status < 300 and status != 207 and data.get("ok", True) is not False:
        return data

    _raise_error(status, data)


def _raise_error(status: int, data: JSONDict) -> NoReturn:
    """Translate an error body into the correct exception subclass and raise it."""

    # Partial delivery (protocol 5.1): top-level ``code``, both lists populated.
    if data.get("code") == "PARTIAL_DELIVERY" or status == 207:
        raise PartialDeliveryError(
            _partial_message(data),
            code="PARTIAL_DELIVERY",
            accepted=list(data.get("accepted", [])),
            rejected=list(data.get("rejected", [])),
            http_status=status,
            raw=data,
        )

    # Standard error envelope (protocol 5): nested ``error`` object.
    err = data.get("error")
    if isinstance(err, dict):
        code = err.get("code")
        exc_cls = exception_for_code(code)
        raise exc_cls(
            err.get("message", f"engine error {code}"),
            code=code,
            retryable=err.get("retryable"),
            smtp_code=err.get("smtp_code"),
            smtp_enhanced=err.get("smtp_enhanced"),
            recipient=err.get("recipient"),
            attempts=err.get("attempts"),
            http_status=status,
            raw=data,
        )

    # A non-2xx without the documented envelope. Do not guess a code from text.
    raise OpenSMTPError(
        f"engine returned status {status}",
        code=None,
        http_status=status,
        raw=data,
    )


def _partial_message(data: JSONDict) -> str:
    accepted = len(data.get("accepted", []))
    rejected = len(data.get("rejected", []))
    return f"partial delivery: {accepted} accepted, {rejected} rejected"
