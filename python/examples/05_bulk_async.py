"""Bulk sending: spool a batch, poll the jobs, and respect the suppression list.

For more than a handful of messages, do not hold an HTTP connection open per send.
Spool them with ``send_batch`` (or ``send_async``), then poll the returned jobs. Hard
bounces land on the local suppression list automatically, and later sends to those
addresses fail fast with ``SuppressedError`` -- which is exactly what keeps your IP
deliverable, so let it happen rather than working around it.
"""

import time

from opensmtp import OpenSMTP, SuppressedError

recipients = [
    "alice@example.com",
    "bob@example.com",
    "carol@example.com",
]

with OpenSMTP(
    default_from="news@mycompany.com",
    queue_mode="disk",  # durable spool; survives a restart mid-send
    concurrency=8,
) as mail:
    # One message per recipient, all spooled in a single call.
    jobs = mail.send_batch(
        [
            {
                "to": address,
                "subject": "This month at My Company",
                "html_body": f"<p>Hello! Here is your update, {address}.</p>",
                "text_body": "Hello! Here is your update.",
                # One-click unsubscribe is required for bulk mail to Gmail and Yahoo.
                "unsubscribe": {"url": f"https://mycompany.com/u/{address}"},
            }
            for address in recipients
        ]
    )
    print(f"spooled {len(jobs)} messages")

    # Poll until every job settles.
    pending = {job.job_id: job for job in jobs}
    while pending:
        for job_id, job in list(pending.items()):
            job.reload()
            if job.is_terminal:
                outcome = "sent" if job.succeeded else f"failed ({job.error})"
                print(f"  {job_id}: {outcome}")
                del pending[job_id]
        if pending:
            time.sleep(2)

    # Inspect what the run added to the suppression list.
    for entry in mail.suppression():
        print(f"suppressed: {entry.recipient} ({entry.reason})")

    # A later send to a bounced address is refused without touching the network.
    try:
        mail.send(to="alice@example.com", subject="Follow-up", text_body="...")
    except SuppressedError as exc:
        print(f"skipped suppressed address: {exc.recipient}")
