"""Send DKIM-signed domain mail in direct mode.

DKIM proves the message really came from your domain, which is what earns inbox
placement for ``from: someone@mycompany.com``. You need three things in place:

1. A key pair. Generate one, keep the private key, publish the public key in DNS.
2. A DNS TXT record at ``<selector>._domainkey.mycompany.com`` holding the public key.
3. A host with outbound port 25 and a PTR record that resolves back to your domain.

Point the client at the private key and the engine signs every message automatically.
Use ``render`` first to confirm the signature is applied before anything is sent.
"""

from opensmtp import OpenSMTP

mail = OpenSMTP(
    strategy="direct",
    dkim_private_key="/etc/opensmtp/dkim/private.pem",
    dkim_domain="mycompany.com",
    dkim_selector="default",  # matches default._domainkey.mycompany.com in DNS
    default_from="ceo@mycompany.com",
    default_from_name="Jordan Rivera",
)

with mail:
    # Dry run: build the MIME and confirm it is signed, without sending.
    preview = mail.render(
        to="board@example.com",
        subject="Quarterly update",
        html_body="<h1>Q3 was strong</h1><p>Full numbers attached next week.</p>",
        text_body="Q3 was strong. Full numbers attached next week.",
    )
    assert "DKIM-Signature" in preview.mime, "signature missing -- check the key path"

    result = mail.send(
        to="board@example.com",
        subject="Quarterly update",
        html_body="<h1>Q3 was strong</h1><p>Full numbers attached next week.</p>",
        text_body="Q3 was strong. Full numbers attached next week.",
    )

print(f"dkim_signed={result.dkim_signed}  tls={result.tls.version}")
