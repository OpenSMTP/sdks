"""Attach a PDF and embed an inline image referenced by Content-ID.

Two distinct mechanisms:

* ``attachments`` -- files the recipient downloads. Pass a path (read and encoded for
  you), a ``(filename, bytes)`` pair, or an ``Attachment`` model.
* ``inline_images`` -- images shown inside the HTML body via ``<img src="cid:...">``.
  The ``cid`` you give is the handle the markup points at.
"""

from pathlib import Path

from opensmtp import Attachment, InlineImage, OpenSMTP

logo_bytes = Path("assets/logo.png").read_bytes()

html = """\
<html>
  <body>
    <img src="cid:company-logo" alt="Logo" width="160">
    <h2>Your invoice is attached</h2>
    <p>Thanks for your business. The PDF is attached to this message.</p>
  </body>
</html>"""

with OpenSMTP(default_from="billing@mycompany.com") as mail:
    result = mail.send(
        to="customer@example.com",
        subject="Invoice #1042",
        text_body="Your invoice is attached as a PDF.",
        html_body=html,
        attachments=[
            # A path on disk -- read and base64-encoded by the SDK:
            "exports/invoice-1042.pdf",
            # Or bytes you already have in memory:
            Attachment(filename="terms.pdf", content=Path("legal/terms.pdf").read_bytes()),
        ],
        inline_images=[
            InlineImage(cid="company-logo", filename="logo.png", content=logo_bytes),
        ],
    )

print(f"sent with attachments: {result.message_id}")
