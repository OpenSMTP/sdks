/**
 * 07 - Render a React component to HTML and send it
 *
 * OpenSMTP imposes no template language: you own the HTML. A clean way to
 * author it is a React component rendered to a static HTML string with
 * `react-dom/server`, then handed to `htmlBody` unchanged.
 *
 * Install the dev-only peers for this example:
 *   npm i -D react react-dom @types/react @types/react-dom
 *
 * Run it:  npx tsx examples/07-react-email.tsx
 */
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { OpenSMTP } from 'opensmtp';

interface WelcomeProps {
  name: string;
  verifyUrl: string;
}

function WelcomeEmail({ name, verifyUrl }: WelcomeProps): JSX.Element {
  return (
    <html>
      <body style={{ fontFamily: 'system-ui, sans-serif', lineHeight: 1.6 }}>
        <h1>Welcome, {name}!</h1>
        <p>We're glad you're here. Confirm your email to get started.</p>
        <p>
          <a
            href={verifyUrl}
            style={{
              background: '#111',
              color: '#fff',
              padding: '10px 18px',
              borderRadius: 8,
              textDecoration: 'none',
            }}
          >
            Verify my email
          </a>
        </p>
      </body>
    </html>
  );
}

const mail = new OpenSMTP({ from: 'noreply@mycompany.com', fromName: 'My Company' });

const html = renderToStaticMarkup(
  createElement(WelcomeEmail, { name: 'Ada', verifyUrl: 'https://mycompany.com/verify?t=abc' }),
);

await mail.send({
  to: 'ada@example.com',
  subject: 'Welcome to My Company',
  htmlBody: `<!doctype html>${html}`,
  textBody: 'Welcome! Confirm your email: https://mycompany.com/verify?t=abc',
});

await mail.close();
