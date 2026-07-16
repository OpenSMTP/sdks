"""A Django email backend backed by OpenSMTP.

Drop this into your project and point Django at it:

    # settings.py
    EMAIL_BACKEND = "myproject.opensmtp_backend.OpenSMTPBackend"
    DEFAULT_FROM_EMAIL = "noreply@mycompany.com"
    OPENSMTP_OPTIONS = {              # optional; forwarded to OpenSMTP(**options)
        "strategy": "relay",
        "relay_host": "smtp.gmail.com",
        "relay_username": "you@gmail.com",
        "relay_password": "app-password",
    }

After that, everything that goes through Django's mail layer -- ``send_mail``,
password-reset emails, ``EmailMultiAlternatives`` -- flows through OpenSMTP. HTML
alternatives and attachments are carried across.
"""

from __future__ import annotations

from typing import Sequence

from django.conf import settings
from django.core.mail.backends.base import BaseEmailBackend
from django.core.mail.message import EmailMessage
from opensmtp import OpenSMTP


class OpenSMTPBackend(BaseEmailBackend):
    """Routes Django's outbound mail through a local OpenSMTP engine."""

    def __init__(self, fail_silently: bool = False, **kwargs: object) -> None:
        super().__init__(fail_silently=fail_silently)
        self._options = dict(getattr(settings, "OPENSMTP_OPTIONS", {}))
        self._client: OpenSMTP | None = None

    def open(self) -> bool:
        if self._client is None:
            self._client = OpenSMTP(autostart=True, **self._options)
            return True
        return False

    def close(self) -> None:
        if self._client is not None:
            self._client.close()
            self._client = None

    def send_messages(self, email_messages: Sequence[EmailMessage]) -> int:
        if not email_messages:
            return 0
        new_connection = self.open()
        assert self._client is not None
        sent = 0
        try:
            for message in email_messages:
                if self._send(self._client, message):
                    sent += 1
        finally:
            if new_connection:
                self.close()
        return sent

    def _send(self, client: OpenSMTP, message: EmailMessage) -> bool:
        recipients = list(message.recipients())
        if not recipients:
            return False

        text_body = message.body if message.content_subtype != "html" else None
        html_body = message.body if message.content_subtype == "html" else None
        # EmailMultiAlternatives carries an HTML part alongside the plain-text body.
        for content, mimetype in getattr(message, "alternatives", []) or []:
            if mimetype == "text/html":
                html_body = content

        attachments = []
        for attachment in message.attachments:
            # Django gives (filename, content, mimetype) tuples.
            filename, content, _mimetype = attachment
            data = content.encode() if isinstance(content, str) else content
            attachments.append((filename or "attachment", data))

        try:
            client.send(
                to=recipients,
                from_=message.from_email or settings.DEFAULT_FROM_EMAIL,
                subject=message.subject,
                text_body=text_body,
                html_body=html_body,
                cc=message.cc or None,
                bcc=message.bcc or None,
                reply_to=(message.reply_to or [None])[0],
                attachments=attachments or None,
            )
            return True
        except Exception:
            if not self.fail_silently:
                raise
            return False
