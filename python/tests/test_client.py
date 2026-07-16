"""End-to-end client behaviour against the stub engine."""

from __future__ import annotations

import json
import os
from pathlib import Path
from typing import Any

import pytest
from opensmtp import (
    Attachment,
    InlineImage,
    OpenSMTP,
    PartialDeliveryError,
    SMTPPermanentError,
    SuppressedError,
    Tracking,
    Unsubscribe,
    errors,
)


def test_handshake_and_health(client: OpenSMTP) -> None:
    assert client.port > 0
    assert client.token == "test-token-0123456789abcdef"
    health = client.health()
    assert health["ok"] is True
    assert health["status"] == "ready"


def test_version_no_auth(client: OpenSMTP) -> None:
    version = client.version()
    assert version["version"] == "1.0.0"


def test_simple_send(client: OpenSMTP) -> None:
    result = client.send(
        to="customer@example.com",
        subject="Hi",
        text_body="Hello there.",
    )
    assert result.ok is True
    assert result.message_id == "<stub@example.com>"
    assert result.strategy_used == "direct"
    assert result.accepted == ["customer@example.com"]
    assert result.tls.version == "TLS1.3"
    assert result.dkim_signed is True


def test_send_to_list(client: OpenSMTP) -> None:
    result = client.send(to=["a@example.com", "b@example.com"], text_body="hi", subject="s")
    assert result.accepted == ["a@example.com", "b@example.com"]


def test_send_requires_a_body(client: OpenSMTP) -> None:
    with pytest.raises(errors.OpenSMTPError, match="text_body or html_body"):
        client.send(to="a@example.com", subject="s")


def test_send_requires_a_sender(make_client: Any) -> None:
    bare = make_client()
    bare.default_from = None
    with pytest.raises(errors.OpenSMTPError, match="sender"):
        bare.send(to="a@example.com", text_body="hi")


@pytest.mark.parametrize(
    ("code", "exc"),
    [
        ("VALIDATION_ERROR", errors.ValidationError),
        ("AUTH_REQUIRED", errors.AuthError),
        ("DNS_ERROR", errors.DNSError),
        ("CONNECTION_ERROR", errors.ConnectionError),
        ("TLS_ERROR", errors.TLSError),
        ("RELAY_AUTH_ERROR", errors.RelayAuthError),
        ("SMTP_TEMPORARY", errors.SMTPTemporaryError),
        ("SMTP_PERMANENT", errors.SMTPPermanentError),
        ("DKIM_ERROR", errors.DKIMError),
        ("RATE_LIMITED", errors.RateLimitedError),
        ("SUPPRESSED", errors.SuppressedError),
        ("TIMEOUT", errors.TimeoutError),
        ("INTERNAL", errors.InternalError),
    ],
)
def test_error_codes_raise_typed_exceptions(client: OpenSMTP, code: str, exc: type) -> None:
    with pytest.raises(exc) as info:
        client.send(to=f"err-{code}@example.com", subject="s", text_body="x")
    assert info.value.code == code


def test_smtp_permanent_carries_smtp_detail(client: OpenSMTP) -> None:
    with pytest.raises(SMTPPermanentError) as info:
        client.send(to="err-SMTP_PERMANENT@example.com", subject="s", text_body="x")
    assert info.value.smtp_code == 550
    assert info.value.smtp_enhanced == "5.1.1"
    assert info.value.retryable is False


def test_retryable_flag_from_payload(client: OpenSMTP) -> None:
    with pytest.raises(errors.SMTPTemporaryError) as info:
        client.send(to="err-SMTP_TEMPORARY@example.com", subject="s", text_body="x")
    assert info.value.retryable is True


def test_suppressed(client: OpenSMTP) -> None:
    with pytest.raises(SuppressedError):
        client.send(to="suppressed@example.com", subject="s", text_body="x")


def test_partial_delivery(client: OpenSMTP) -> None:
    with pytest.raises(PartialDeliveryError) as info:
        client.send(to="partial@example.com", subject="s", text_body="x")
    assert info.value.accepted == ["good@example.com"]
    assert info.value.rejected[0]["recipient"] == "partial@example.com"


def test_idempotency_replay(client: OpenSMTP) -> None:
    first = client.send(to="a@example.com", subject="s", text_body="x", idempotency_key="k-1")
    assert first.idempotent_replay is False
    second = client.send(to="a@example.com", subject="s", text_body="x", idempotency_key="k-1")
    assert second.idempotent_replay is True


def test_attachment_from_path(client: OpenSMTP, tmp_path: Path) -> None:
    pdf = tmp_path / "invoice.pdf"
    pdf.write_bytes(b"%PDF-1.4 fake")
    result = client.send(
        to="a@example.com",
        subject="s",
        text_body="x",
        attachments=[str(pdf)],
    )
    assert result.ok is True


def test_attachment_encoding_shape() -> None:
    from opensmtp.client import _normalize_attachment

    payload = _normalize_attachment(("data.bin", b"\x00\x01\x02"))
    assert payload["filename"] == "data.bin"
    assert payload["content"] == "AAEC"  # base64 of 0x00 0x01 0x02


def test_attachment_model_and_content_type() -> None:
    from opensmtp.client import _normalize_attachment

    payload = _normalize_attachment(Attachment(filename="a.pdf", content=b"x"))
    assert payload["content_type"] == "application/pdf"
    assert payload["content"] == "eA=="


def test_inline_image_shape() -> None:
    from opensmtp.client import _normalize_inline_image

    payload = _normalize_inline_image(InlineImage(cid="logo", filename="logo.png", content=b"x"))
    assert payload["cid"] == "logo"
    assert payload["content_type"] == "image/png"


def test_render_returns_mime(client: OpenSMTP) -> None:
    rendered = client.render(to="a@example.com", subject="Hi", text_body="body")
    assert rendered.ok is True
    assert "Subject: Hi" in rendered.mime
    assert rendered.size_bytes and rendered.size_bytes > 0


def test_unsubscribe_and_tracking_payload(client: OpenSMTP) -> None:
    result = client.send(
        to="a@example.com",
        subject="s",
        html_body="<p>hi</p>",
        unsubscribe=Unsubscribe(url="https://x.com/u/1", mailto="unsub@x.com"),
        tracking=Tracking(opens=True, clicks=True, base_url="https://track.x.com"),
    )
    assert result.ok is True


def test_async_send_and_poll(client: OpenSMTP) -> None:
    job = client.send_async(to="a@example.com", subject="s", text_body="x")
    assert job.status == "queued"
    assert not job.is_terminal
    settled = job.wait(timeout=10, poll_interval=0.01)
    assert settled.succeeded
    assert settled.status == "sent"


def test_batch(client: OpenSMTP) -> None:
    jobs = client.send_batch(
        [
            {"to": "a@example.com", "subject": "1", "text_body": "x"},
            {"to": "b@example.com", "subject": "2", "text_body": "y"},
        ]
    )
    assert len(jobs) == 2
    assert all(j.job_id for j in jobs)


def test_jobs_listing_and_cancel(client: OpenSMTP) -> None:
    job = client.send_async(to="a@example.com", subject="s", text_body="x")
    listed = client.jobs()
    assert any(j.job_id == job.job_id for j in listed)
    assert client.cancel(job.job_id) is True


def test_suppression_list(client: OpenSMTP) -> None:
    entries = client.suppression()
    assert entries
    assert entries[0].recipient == "dead@example.com"
    assert entries[0].reason == "mailbox_not_found"


def test_context_manager_cleans_up(stub_binary: Path) -> None:
    env = dict(os.environ)
    env["STUB_TOKEN"] = "test-token-0123456789abcdef"
    with OpenSMTP(binary_path=str(stub_binary), env=env, default_from="a@x.com") as mail:
        proc = mail._process
        assert proc is not None
        assert proc.returncode is None
    # After the block the subprocess is gone.
    assert proc.returncode is not None


def test_env_mapping(stub_binary: Path, tmp_path: Path) -> None:
    dump = tmp_path / "env.json"
    env = dict(os.environ)
    env["STUB_TOKEN"] = "test-token-0123456789abcdef"
    env["STUB_ENV_DUMP"] = str(dump)
    client = OpenSMTP(
        binary_path=str(stub_binary),
        env=env,
        default_from="a@x.com",
        strategy="relay",
        relay_host="smtp.gmail.com",
        relay_port=587,
        relay_username="user@gmail.com",
        relay_password="secret",
        dkim_selector="mail",
        rate_adaptive=False,
        max_retries=5,
    )
    try:
        received = json.loads(dump.read_text())
    finally:
        client.close()

    assert received["OPENSMTP_STRATEGY"] == "relay"
    assert received["OPENSMTP_RELAY_HOST"] == "smtp.gmail.com"
    assert received["OPENSMTP_RELAY_PORT"] == "587"
    assert received["OPENSMTP_RELAY_USERNAME"] == "user@gmail.com"
    assert received["OPENSMTP_RELAY_PASSWORD"] == "secret"
    assert received["OPENSMTP_DKIM_SELECTOR"] == "mail"
    assert received["OPENSMTP_RATE_ADAPTIVE"] == "false"  # bool rendered as lowercase
    assert received["OPENSMTP_MAX_RETRIES"] == "5"


def test_unknown_config_kwarg_rejected(stub_binary: Path) -> None:
    with pytest.raises(TypeError, match="unexpected configuration"):
        OpenSMTP(binary_path=str(stub_binary), autostart=False, not_a_real_option=1)
