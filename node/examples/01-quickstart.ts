/**
 * 01 - Quickstart
 *
 * The whole promise of OpenSMTP: send an email from your own machine in three
 * lines, with no cloud API, no account, and no monthly bill.
 *
 * Run it:  npx tsx examples/01-quickstart.ts
 */
import { OpenSMTP } from 'opensmtp';

const mail = new OpenSMTP({ from: 'noreply@mycompany.com' });

await mail.send({
  to: 'customer@example.com',
  subject: 'Welcome aboard',
  htmlBody: '<h1>Welcome!</h1><p>Thanks for signing up.</p>',
});

// The engine spawned on the first send; close it when your script is done.
await mail.close();
