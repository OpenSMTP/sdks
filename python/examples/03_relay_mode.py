"""Send through an SMTP relay (Gmail, a corporate server, any provider).

Relay mode is the right choice from a laptop, a CI runner, or any host where outbound
port 25 is blocked -- you hand the message to a server that is allowed to send, and it
does the delivery. Configure it entirely through the client constructor.

For Gmail you must use an app password, not your account password, and 2FA must be on.
"""

import os

from opensmtp import OpenSMTP, RelayAuthError

mail = OpenSMTP(
    strategy="relay",
    relay_host="smtp.gmail.com",
    relay_port=587,
    relay_tls="starttls",  # STARTTLS on 587; use "tls" on 465 for implicit TLS
    relay_username=os.environ["GMAIL_USER"],
    relay_password=os.environ["GMAIL_APP_PASSWORD"],
    default_from=os.environ["GMAIL_USER"],
)

try:
    with mail:
        result = mail.send(
            to="friend@example.com",
            subject="Sent through a relay",
            text_body="This went out through Gmail's SMTP relay.",
        )
    print(f"relay delivery ok: {result.strategy_used} -> {result.mx_host}")
except RelayAuthError as exc:
    # Never parse the message; branch on the typed error.
    print(f"the relay rejected the credentials: {exc.message}")
