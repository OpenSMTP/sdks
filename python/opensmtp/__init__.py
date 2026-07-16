"""OpenSMTP -- the universal local mail engine, for Python.

Send mail directly from your own infrastructure, no third-party email API. The SDK
manages a small native engine as a subprocess and speaks to it over loopback HTTP.

    from opensmtp import OpenSMTP

    with OpenSMTP(default_from="noreply@mycompany.com") as mail:
        mail.send(
            to="customer@gmail.com",
            subject="Welcome",
            text_body="Thanks for signing up.",
            html_body="<h1>Welcome</h1><p>Thanks for signing up.</p>",
        )
"""

from __future__ import annotations

from .client import OpenSMTP
from .errors import (
    AuthError,
    BinaryError,
    ConnectionError,
    DKIMError,
    DNSError,
    HandshakeError,
    InternalError,
    OpenSMTPError,
    PartialDeliveryError,
    RateLimitedError,
    RelayAuthError,
    SMTPPermanentError,
    SMTPTemporaryError,
    SuppressedError,
    TimeoutError,
    TLSError,
    ValidationError,
)
from .job import Job
from .models import (
    Attachment,
    InlineImage,
    RenderResult,
    SendResult,
    SuppressionEntry,
    TLSInfo,
    Tracking,
    Unsubscribe,
)

__version__ = "1.0.0"

__all__ = [
    "OpenSMTP",
    "Job",
    "Attachment",
    "InlineImage",
    "Unsubscribe",
    "Tracking",
    "TLSInfo",
    "SendResult",
    "RenderResult",
    "SuppressionEntry",
    # Errors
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
    "__version__",
]
