"""Exception hierarchy for the OpenSMTP SDK.

Every error the local engine returns carries a stable ``code`` (see the protocol,
section 5). Callers branch on the exception *type* or on :attr:`OpenSMTPError.retryable`
-- never on the human-facing ``message`` string, which is not part of the contract and
may change between releases.
"""

from __future__ import annotations

from typing import Any, Dict, List, Optional, Type

__all__ = [
    "OpenSMTPError",
    "ValidationError",
    "AuthError",
    "DNSError",
    "ConnectionError",
    "TLSError",
    "RelayAuthError",
    "SMTPTemporaryError",
    "SMTPPermanentError",
    "DKIMError",
    "RateLimitedError",
    "SuppressedError",
    "TimeoutError",
    "PartialDeliveryError",
    "InternalError",
    "BinaryError",
    "HandshakeError",
    "exception_for_code",
]


class OpenSMTPError(Exception):
    """Base class for every error raised by the SDK.

    Attributes:
        code: The stable machine code from the protocol (e.g. ``"SMTP_PERMANENT"``),
            or ``None`` for client-side failures that never reached the engine.
        message: Human-facing description. Useful for logs; never branch on it.
        retryable: Whether re-sending the same request could plausibly succeed.
        smtp_code: The upstream SMTP status code (e.g. ``550``) when one applies.
        smtp_enhanced: The RFC 3463 enhanced status code (e.g. ``"5.1.1"``).
        recipient: The address a per-recipient failure refers to, if any.
        attempts: How many delivery attempts the engine made.
        http_status: The HTTP status the local engine responded with.
        raw: The decoded response body, for callers that need the untyped detail.
    """

    #: Default retryability for the class; instances may override from the payload.
    default_retryable: bool = False

    def __init__(
        self,
        message: str,
        *,
        code: Optional[str] = None,
        retryable: Optional[bool] = None,
        smtp_code: Optional[int] = None,
        smtp_enhanced: Optional[str] = None,
        recipient: Optional[str] = None,
        attempts: Optional[int] = None,
        http_status: Optional[int] = None,
        raw: Optional[Dict[str, Any]] = None,
    ) -> None:
        super().__init__(message)
        self.message = message
        self.code = code
        self.retryable = self.default_retryable if retryable is None else retryable
        self.smtp_code = smtp_code
        self.smtp_enhanced = smtp_enhanced
        self.recipient = recipient
        self.attempts = attempts
        self.http_status = http_status
        self.raw = raw or {}


class ValidationError(OpenSMTPError):
    """Malformed payload: bad address, empty body, oversize, header injection."""

    default_retryable = False


class AuthError(OpenSMTPError):
    """Missing or invalid bearer token on the local API."""

    default_retryable = False


class DNSError(OpenSMTPError):
    """MX lookup failed or returned no usable host."""

    default_retryable = True


class ConnectionError(OpenSMTPError):
    """TCP connect failed or timed out -- classically a blocked port 25."""

    default_retryable = True


class TLSError(OpenSMTPError):
    """STARTTLS negotiation or certificate verification failed."""

    default_retryable = False


class RelayAuthError(OpenSMTPError):
    """The configured relay rejected the supplied credentials."""

    default_retryable = False


class SMTPTemporaryError(OpenSMTPError):
    """Recipient returned a 4xx after retries were exhausted; try again later."""

    default_retryable = True


class SMTPPermanentError(OpenSMTPError):
    """Recipient returned a 5xx: mailbox gone, blocked, or rejected outright."""

    default_retryable = False


class DKIMError(OpenSMTPError):
    """The DKIM private key was unreadable or unusable."""

    default_retryable = False


class RateLimitedError(OpenSMTPError):
    """The local rate limiter shed the request."""

    default_retryable = True


class SuppressedError(OpenSMTPError):
    """Recipient is on the local hard-bounce suppression list.

    Pass ``skip_suppression=True`` to override, but understand that repeatedly
    mailing a dead address is what convinces providers you are a spammer.
    """

    default_retryable = False


class TimeoutError(OpenSMTPError):
    """The whole operation exceeded the configured per-send deadline."""

    default_retryable = True


class InternalError(OpenSMTPError):
    """An engine-side bug. Should never surface; report it if it does."""

    default_retryable = False


class PartialDeliveryError(OpenSMTPError):
    """Some recipients were accepted and others rejected (HTTP 207).

    This is neither a clean success nor a clean failure: treating it as either one
    silently loses mail or double-sends on retry. Inspect :attr:`accepted` and
    :attr:`rejected` and re-send only to the addresses that failed retryably.

    Attributes:
        accepted: Addresses the message was delivered to.
        rejected: One dict per failed recipient, each with ``recipient``,
            ``smtp_code``, and ``message`` keys.
    """

    default_retryable = False

    def __init__(
        self,
        message: str,
        *,
        accepted: Optional[List[str]] = None,
        rejected: Optional[List[Dict[str, Any]]] = None,
        **kwargs: Any,
    ) -> None:
        super().__init__(message, **kwargs)
        self.accepted: List[str] = accepted or []
        self.rejected: List[Dict[str, Any]] = rejected or []


class BinaryError(OpenSMTPError):
    """The engine binary could not be located, downloaded, or verified."""

    default_retryable = False


class HandshakeError(OpenSMTPError):
    """The binary started but never completed the ``READY_ON_PORT`` handshake.

    Its captured stderr is included in :attr:`message` -- a silent "connection
    refused" here is the worst debugging experience the system can produce, so the
    SDK always surfaces what the process printed before it gave up or died.
    """

    default_retryable = False


# Protocol ``code`` -> exception class. The one place codes are mapped; keep it in
# sync with section 5 of the protocol and nowhere else.
_CODE_MAP: Dict[str, Type[OpenSMTPError]] = {
    "VALIDATION_ERROR": ValidationError,
    "AUTH_REQUIRED": AuthError,
    "DNS_ERROR": DNSError,
    "CONNECTION_ERROR": ConnectionError,
    "TLS_ERROR": TLSError,
    "RELAY_AUTH_ERROR": RelayAuthError,
    "SMTP_TEMPORARY": SMTPTemporaryError,
    "SMTP_PERMANENT": SMTPPermanentError,
    "DKIM_ERROR": DKIMError,
    "RATE_LIMITED": RateLimitedError,
    "SUPPRESSED": SuppressedError,
    "TIMEOUT": TimeoutError,
    "INTERNAL": InternalError,
    "PARTIAL_DELIVERY": PartialDeliveryError,
}


def exception_for_code(code: Optional[str]) -> Type[OpenSMTPError]:
    """Return the exception class registered for a protocol ``code``.

    Unknown codes fall back to the base :class:`OpenSMTPError` so a future engine
    that adds a code does not crash an older SDK.
    """

    if code is None:
        return OpenSMTPError
    return _CODE_MAP.get(code, OpenSMTPError)
