"""The error-code -> exception mapping and the retryable flag."""

from __future__ import annotations

import pytest
from opensmtp import errors


@pytest.mark.parametrize(
    ("code", "expected", "retryable"),
    [
        ("VALIDATION_ERROR", errors.ValidationError, False),
        ("AUTH_REQUIRED", errors.AuthError, False),
        ("DNS_ERROR", errors.DNSError, True),
        ("CONNECTION_ERROR", errors.ConnectionError, True),
        ("TLS_ERROR", errors.TLSError, False),
        ("RELAY_AUTH_ERROR", errors.RelayAuthError, False),
        ("SMTP_TEMPORARY", errors.SMTPTemporaryError, True),
        ("SMTP_PERMANENT", errors.SMTPPermanentError, False),
        ("DKIM_ERROR", errors.DKIMError, False),
        ("RATE_LIMITED", errors.RateLimitedError, True),
        ("SUPPRESSED", errors.SuppressedError, False),
        ("TIMEOUT", errors.TimeoutError, True),
        ("INTERNAL", errors.InternalError, False),
        ("PARTIAL_DELIVERY", errors.PartialDeliveryError, False),
    ],
)
def test_code_maps_to_class_and_default_retryable(
    code: str, expected: type, retryable: bool
) -> None:
    cls = errors.exception_for_code(code)
    assert cls is expected
    assert cls.default_retryable is retryable


def test_unknown_code_falls_back_to_base() -> None:
    assert errors.exception_for_code("SOMETHING_NEW") is errors.OpenSMTPError
    assert errors.exception_for_code(None) is errors.OpenSMTPError


def test_every_subclass_is_an_opensmtp_error() -> None:
    for code in [
        "VALIDATION_ERROR",
        "AUTH_REQUIRED",
        "DNS_ERROR",
        "CONNECTION_ERROR",
        "TLS_ERROR",
        "RELAY_AUTH_ERROR",
        "SMTP_TEMPORARY",
        "SMTP_PERMANENT",
        "DKIM_ERROR",
        "RATE_LIMITED",
        "SUPPRESSED",
        "TIMEOUT",
        "INTERNAL",
        "PARTIAL_DELIVERY",
    ]:
        assert issubclass(errors.exception_for_code(code), errors.OpenSMTPError)


def test_payload_retryable_overrides_default() -> None:
    # The engine's ``retryable`` field wins over the class default when supplied.
    exc = errors.SMTPPermanentError("x", code="SMTP_PERMANENT", retryable=True)
    assert exc.retryable is True
    exc2 = errors.DNSError("x", code="DNS_ERROR")
    assert exc2.retryable is True


def test_attributes_are_carried() -> None:
    exc = errors.SMTPPermanentError(
        "550 no such user",
        code="SMTP_PERMANENT",
        smtp_code=550,
        smtp_enhanced="5.1.1",
        recipient="typo@gmail.com",
        attempts=1,
        http_status=502,
    )
    assert exc.code == "SMTP_PERMANENT"
    assert exc.smtp_code == 550
    assert exc.smtp_enhanced == "5.1.1"
    assert exc.recipient == "typo@gmail.com"
    assert exc.attempts == 1
    assert exc.http_status == 502


def test_partial_delivery_carries_lists() -> None:
    exc = errors.PartialDeliveryError(
        "partial",
        accepted=["good@x.com"],
        rejected=[{"recipient": "bad@x.com", "smtp_code": 550}],
    )
    assert exc.accepted == ["good@x.com"]
    assert exc.rejected[0]["recipient"] == "bad@x.com"
