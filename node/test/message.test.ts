import { Buffer } from 'node:buffer';
import { describe, expect, it } from 'vitest';
import { serializeMessage } from '../src/message.js';

describe('serializeMessage wire format', () => {
  it('produces the exact snake_case field names the protocol expects', () => {
    const body = serializeMessage(
      {
        to: 'user@test.dev',
        fromName: 'Acme',
        replyTo: 'support@test.dev',
        returnPath: 'bounces@test.dev',
        subject: 'Hi',
        textBody: 'plain',
        htmlBody: '<b>hi</b>',
        idempotencyKey: 'order-1',
        skipSuppression: true,
      },
      { defaultFrom: 'noreply@test.dev' },
    );
    expect(body).toMatchObject({
      from: 'noreply@test.dev',
      from_name: 'Acme',
      to: ['user@test.dev'],
      reply_to: 'support@test.dev',
      return_path: 'bounces@test.dev',
      subject: 'Hi',
      text_body: 'plain',
      html_body: '<b>hi</b>',
      idempotency_key: 'order-1',
      skip_suppression: true,
    });
  });

  it('arrayifies to/cc/bcc from single strings', () => {
    const body = serializeMessage({ to: 'a@test.dev', cc: 'b@test.dev', bcc: 'c@test.dev', textBody: 'x' });
    expect(body.to).toEqual(['a@test.dev']);
    expect(body.cc).toEqual(['b@test.dev']);
    expect(body.bcc).toEqual(['c@test.dev']);
  });

  it('base64-encodes Buffer attachment/inline content and keeps a path by reference', () => {
    const body = serializeMessage({
      to: 'a@test.dev',
      textBody: 'x',
      attachments: [
        { filename: 'a.txt', content: Buffer.from('hello') },
        { filename: 'b.pdf', path: '/tmp/b.pdf' },
      ],
      inlineImages: [{ cid: 'logo', filename: 'logo.png', content: Buffer.from([1, 2, 3]), contentType: 'image/png' }],
    });
    const atts = body.attachments as any[];
    expect(atts[0].content).toBe(Buffer.from('hello').toString('base64'));
    expect(atts[1].path).toBe('/tmp/b.pdf');
    expect(atts[1].content).toBeUndefined();
    const imgs = body.inline_images as any[];
    expect(imgs[0].cid).toBe('logo');
    expect(imgs[0].content_type).toBe('image/png');
    expect(imgs[0].content).toBe(Buffer.from([1, 2, 3]).toString('base64'));
  });

  it('passes an already-base64 string through untouched', () => {
    const body = serializeMessage({
      to: 'a@test.dev',
      textBody: 'x',
      attachments: [{ filename: 'a.txt', content: 'YWxyZWFkeQ==' }],
    });
    expect((body.attachments as any[])[0].content).toBe('YWxyZWFkeQ==');
  });

  it('preserves custom header names verbatim', () => {
    const body = serializeMessage({
      to: 'a@test.dev',
      textBody: 'x',
      headers: { 'List-Unsubscribe': '<https://x/u>', 'X-Entity-Ref-ID': '42' },
    });
    expect(body.headers).toEqual({ 'List-Unsubscribe': '<https://x/u>', 'X-Entity-Ref-ID': '42' });
  });

  it('emits unsubscribe and tracking blocks in snake_case', () => {
    const body = serializeMessage({
      to: 'a@test.dev',
      textBody: 'x',
      unsubscribe: { url: 'https://x/u', mailto: 'u@test.dev' },
      tracking: { opens: true, clicks: true, baseUrl: 'https://track.test' },
    });
    expect(body.unsubscribe).toEqual({ url: 'https://x/u', mailto: 'u@test.dev' });
    expect(body.tracking).toEqual({ opens: true, clicks: true, base_url: 'https://track.test' });
  });

  it('lets a per-message from override the client default', () => {
    const body = serializeMessage({ to: 'a@test.dev', from: 'ceo@test.dev', textBody: 'x' }, { defaultFrom: 'noreply@test.dev' });
    expect(body.from).toBe('ceo@test.dev');
  });

  it('sets async only when requested', () => {
    expect(serializeMessage({ to: 'a@test.dev', textBody: 'x' }).async).toBeUndefined();
    expect(serializeMessage({ to: 'a@test.dev', textBody: 'x' }, { async: true }).async).toBe(true);
  });
});
