/**
 * 03 - Sending through an SMTP relay
 *
 * On a laptop, a CI runner, or a serverless platform, outbound port 25 is
 * almost always blocked, so direct delivery can't work. Relay mode hands the
 * message to an SMTP server you already have credentials for (Gmail, a
 * transactional provider, your company's mail server) and lets it deliver.
 *
 * `strategy: 'auto'` tries direct first and falls back to the relay - one code
 * path that works both on a clean VPS and on a restricted network.
 *
 * Run it:  npx tsx examples/03-relay-mode.ts
 */
import { OpenSMTP } from 'opensmtp';

const mail = new OpenSMTP({
  from: 'alerts@mycompany.com',
  strategy: 'relay',
  relayHost: 'smtp.gmail.com',
  relayPort: 587,
  relayTls: 'starttls',
  relayUsername: process.env.SMTP_USER,
  relayPassword: process.env.SMTP_PASS,
});

const result = await mail.send({
  to: 'oncall@mycompany.com',
  subject: '[ALERT] Disk usage above 90%',
  textBody: 'db-primary is at 92% disk. Check before it fills.',
});

console.log(`Delivered via ${result.strategyUsed} to ${result.mxHost ?? 'relay'}`);

await mail.close();
