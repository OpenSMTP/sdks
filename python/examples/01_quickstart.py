"""Quickstart: send a plain-text email in three lines.

Run it:

    export OPENSMTP_STRATEGY=relay
    export OPENSMTP_RELAY_HOST=smtp.gmail.com
    export OPENSMTP_RELAY_USERNAME=you@gmail.com
    export OPENSMTP_RELAY_PASSWORD=your-app-password
    python 01_quickstart.py

Direct mode (the default) needs a server with outbound port 25 open; from a laptop,
use relay mode as shown above.
"""

from opensmtp import OpenSMTP

with OpenSMTP(default_from="noreply@mycompany.com") as mail:
    result = mail.send(
        to="customer@example.com",
        subject="Hello from OpenSMTP",
        text_body="This message was sent straight from my own infrastructure.",
    )

print(f"sent {result.message_id} via {result.strategy_used} to {result.accepted}")
