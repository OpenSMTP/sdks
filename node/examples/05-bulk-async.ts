/**
 * 05 - Bulk sending, async jobs, and bounce hygiene
 *
 * Holding an HTTP connection open per message is absurd for bulk. Instead spool
 * the messages with `sendBatch` (or `sendAsync`), then poll the jobs for their
 * outcomes. Hard bounces are written to a local suppression list automatically;
 * respecting it is the single most important thing you can do for your IP's
 * reputation, so mail the suppressed addresses never again.
 *
 * Bulk mail to Gmail/Yahoo also *requires* one-click unsubscribe headers since
 * Feb 2024 - pass `unsubscribe` and the engine emits the correct header pair.
 *
 * Run it:  npx tsx examples/05-bulk-async.ts
 */
import { OpenSMTP, type Job } from 'opensmtp';

const mail = new OpenSMTP({ from: 'news@mycompany.com' });

const audience = [
  { email: 'ada@example.com', name: 'Ada' },
  { email: 'grace@example.com', name: 'Grace' },
  { email: 'alan@example.com', name: 'Alan' },
];

// Spool everything at once; each message comes back as a job id.
const jobs = await mail.sendBatch(
  audience.map((person) => ({
    to: person.email,
    subject: 'Our July product update',
    htmlBody: `<p>Hi ${person.name}, here's what shipped this month...</p>`,
    textBody: `Hi ${person.name}, here's what shipped this month...`,
    unsubscribe: {
      url: `https://mycompany.com/u/${encodeURIComponent(person.email)}`,
      mailto: 'unsubscribe@mycompany.com',
    },
  })),
);

console.log(`Queued ${jobs.length} messages.`);

// Poll each job until it reaches a terminal state.
async function settle(job: Job): Promise<Job> {
  let current = job;
  while (current.status === 'queued' || current.status === 'sending' || current.status === 'deferred') {
    await new Promise((r) => setTimeout(r, 500));
    current = await mail.job(current.jobId);
  }
  return current;
}

const outcomes = await Promise.all(jobs.map(settle));
for (const job of outcomes) {
  if (job.status === 'sent') console.log(`✓ ${job.messageId}`);
  else console.log(`✗ ${job.jobId} failed: ${job.error?.code} - ${job.error?.message}`);
}

// Anything that hard-bounced is now on the local suppression list.
const suppressed = await mail.suppression();
if (suppressed.length) {
  console.log('Suppressed (do not mail again):');
  for (const entry of suppressed) console.log(`  ${entry.recipient} - ${entry.reason}`);
}

await mail.close();
