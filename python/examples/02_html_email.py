"""HTML email with a plain-text fallback, built from a plain f-string template.

You own the markup. Use any templating you like -- an f-string here, or Jinja, or a
rendered component -- and hand the final string to ``html_body``. Always pass a
``text_body`` too: clients with HTML disabled fall back to it, and its presence is a
small but real deliverability signal.
"""

from __future__ import annotations

from opensmtp import OpenSMTP


def welcome_email(name: str, verify_url: str) -> tuple[str, str]:
    text = (
        f"Hi {name},\n\nThanks for signing up. Verify your email here:\n{verify_url}\n\n-- The Team"
    )
    html = f"""\
<!doctype html>
<html>
  <body style="font-family: system-ui, sans-serif; color: #1a1a1a;">
    <h1 style="color: #2563eb;">Welcome, {name}!</h1>
    <p>Thanks for signing up. Please confirm your address:</p>
    <p>
      <a href="{verify_url}"
         style="background:#2563eb;color:#fff;padding:10px 18px;
                border-radius:6px;text-decoration:none;">Verify email</a>
    </p>
    <p style="color:#666;font-size:13px;">If the button does not work, paste this
       link into your browser:<br>{verify_url}</p>
  </body>
</html>"""
    return text, html


with OpenSMTP(default_from="noreply@mycompany.com", default_from_name="My Company") as mail:
    text_body, html_body = welcome_email("Ada", "https://mycompany.com/verify/abc123")
    result = mail.send(
        to="ada@example.com",
        subject="Welcome to My Company",
        text_body=text_body,
        html_body=html_body,
    )

print(f"delivered: {result.ok}  message-id: {result.message_id}")
