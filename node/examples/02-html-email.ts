/**
 * 02 - HTML email with a plain-text fallback
 *
 * You build the HTML however you like - here, a plain template literal. Always
 * pair it with a `textBody`: clients that disable HTML fall back to it, and its
 * presence measurably helps deliverability. (If you omit it, the engine derives
 * one for you, but supplying your own always wins.)
 *
 * Run it:  npx tsx examples/02-html-email.ts
 */
import { OpenSMTP } from 'opensmtp';

const mail = new OpenSMTP({ from: 'noreply@mycompany.com', fromName: 'My Company' });

const name = 'Ada';
const link = 'https://mycompany.com/verify?token=abc123';

const htmlBody = `
  <!doctype html>
  <html>
    <body style="font-family: system-ui, sans-serif; line-height: 1.6;">
      <h1>Hi ${name} 👋</h1>
      <p>Please confirm your email address to finish setting up your account.</p>
      <p>
        <a href="${link}"
           style="background:#111;color:#fff;padding:10px 18px;border-radius:8px;text-decoration:none;">
          Verify my email
        </a>
      </p>
      <p style="color:#666;font-size:13px;">If the button doesn't work, paste this link: ${link}</p>
    </body>
  </html>
`;

const textBody = `Hi ${name},\n\nConfirm your email to finish setting up your account:\n${link}\n`;

const result = await mail.send({
  to: 'ada@example.com',
  subject: 'Confirm your email',
  htmlBody,
  textBody,
});

console.log(`Sent ${result.messageId} via ${result.strategyUsed} in ${result.durationMs}ms`);

await mail.close();
