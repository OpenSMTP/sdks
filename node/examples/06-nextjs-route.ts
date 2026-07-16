/**
 * 06 - Next.js App Router route handler
 *
 * Drop this at `app/api/contact/route.ts`. It sends a message on POST and maps
 * OpenSMTP's typed errors onto sensible HTTP responses.
 *
 * Reuse a single client across requests: construction is cheap and the engine
 * starts lazily, but keeping one instance avoids spawning a process per request.
 * On a long-lived server you rarely call `close()`; the SDK's exit hooks make
 * sure the engine never outlives your app.
 */
import { OpenSMTP, OpenSMTPError, ValidationError } from 'opensmtp';

// Module-scoped singleton - shared across route invocations.
const mail = new OpenSMTP({ from: 'website@mycompany.com' });

export async function POST(request: Request): Promise<Response> {
  const { email, message } = (await request.json()) as { email?: string; message?: string };

  if (!email || !message) {
    return Response.json({ error: 'email and message are required' }, { status: 400 });
  }

  try {
    const result = await mail.send({
      to: 'support@mycompany.com',
      replyTo: email,
      subject: `New contact form message from ${email}`,
      textBody: message,
    });
    return Response.json({ ok: true, messageId: result.messageId });
  } catch (err) {
    if (err instanceof ValidationError) {
      return Response.json({ error: err.message }, { status: 400 });
    }
    if (err instanceof OpenSMTPError) {
      // `retryable` tells the client whether trying again could help.
      return Response.json(
        { error: err.code, retryable: err.retryable },
        { status: err.retryable ? 503 : 502 },
      );
    }
    throw err;
  }
}
