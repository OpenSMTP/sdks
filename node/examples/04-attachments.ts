/**
 * 04 - Attachments and inline images
 *
 * Two ways to attach a file:
 *   - `content`: pass a Buffer (or a base64 string) - best for bytes you
 *     already have in memory.
 *   - `path`:    point at a file on disk - the engine streams it straight onto
 *     the wire without buffering the whole thing in memory.
 *
 * Inline images are referenced from the HTML with `cid:` and travel in the same
 * message, so they render without an external fetch.
 *
 * Run it:  npx tsx examples/04-attachments.ts
 */
import { readFile } from 'node:fs/promises';
import { OpenSMTP } from 'opensmtp';

const mail = new OpenSMTP({ from: 'billing@mycompany.com' });

const logo = await readFile(new URL('./assets/logo.png', import.meta.url)).catch(() => Buffer.alloc(0));

await mail.send({
  to: 'customer@example.com',
  subject: 'Your invoice for July',
  htmlBody: `
    <img src="cid:logo" alt="My Company" width="120" />
    <h2>Invoice #1042</h2>
    <p>Your invoice is attached as a PDF.</p>
  `,
  textBody: 'Invoice #1042 is attached as a PDF.',
  inlineImages: [{ cid: 'logo', filename: 'logo.png', content: logo }],
  attachments: [
    // Streamed from disk - never fully buffered in memory:
    { filename: 'invoice-1042.pdf', path: '/var/exports/invoice-1042.pdf' },
    // Or provide the bytes directly:
    // { filename: 'summary.txt', content: Buffer.from('Thank you for your business!') },
  ],
});

await mail.close();
