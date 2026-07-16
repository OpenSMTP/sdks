/**
 * Serializes a {@link Message} to the exact wire shape `/v1/send` expects.
 *
 * Built by hand rather than by generic key conversion, because a message
 * carries a `headers` map whose keys are real email header names that must not
 * be mangled, and attachment bytes that need base64 encoding.
 */

import { Buffer } from 'node:buffer';
import type { Attachment, InlineImage, Message, Recipients } from './types.js';

function toList(value: Recipients | undefined): string[] | undefined {
  if (value === undefined) return undefined;
  return Array.isArray(value) ? value : [value];
}

function encodeContent(content: Buffer | Uint8Array | string): string {
  if (typeof content === 'string') return content; // already base64
  return Buffer.from(content).toString('base64');
}

function serializeAttachment(a: Attachment): Record<string, unknown> {
  const out: Record<string, unknown> = { filename: a.filename };
  if (a.contentType) out.content_type = a.contentType;
  if (a.path) {
    out.path = a.path;
  } else if (a.content !== undefined) {
    out.content = encodeContent(a.content);
  }
  return out;
}

function serializeInlineImage(img: InlineImage): Record<string, unknown> {
  const out: Record<string, unknown> = {
    cid: img.cid,
    filename: img.filename,
    content: encodeContent(img.content),
  };
  if (img.contentType) out.content_type = img.contentType;
  return out;
}

/** Extra context the client folds into a message before serializing. */
export interface SerializeContext {
  defaultFrom?: string;
  defaultFromName?: string;
  /** Force async spooling regardless of the message. */
  async?: boolean;
}

/** Produce the JSON-ready request body for `/v1/send`, `/v1/render`, batch. */
export function serializeMessage(message: Message, ctx: SerializeContext = {}): Record<string, unknown> {
  const from = message.from ?? ctx.defaultFrom;
  const fromName = message.fromName ?? ctx.defaultFromName;

  const body: Record<string, unknown> = {};
  if (from !== undefined) body.from = from;
  if (fromName !== undefined) body.from_name = fromName;

  const to = toList(message.to);
  if (to !== undefined) body.to = to;
  const cc = toList(message.cc);
  if (cc !== undefined) body.cc = cc;
  const bcc = toList(message.bcc);
  if (bcc !== undefined) body.bcc = bcc;

  if (message.replyTo !== undefined) body.reply_to = message.replyTo;
  if (message.returnPath !== undefined) body.return_path = message.returnPath;
  if (message.subject !== undefined) body.subject = message.subject;
  if (message.textBody !== undefined) body.text_body = message.textBody;
  if (message.htmlBody !== undefined) body.html_body = message.htmlBody;

  if (message.headers !== undefined) body.headers = message.headers;

  if (message.attachments?.length) {
    body.attachments = message.attachments.map(serializeAttachment);
  }
  if (message.inlineImages?.length) {
    body.inline_images = message.inlineImages.map(serializeInlineImage);
  }

  if (message.strategy !== undefined) body.strategy = message.strategy;
  if (message.idempotencyKey !== undefined) body.idempotency_key = message.idempotencyKey;
  if (message.skipSuppression !== undefined) body.skip_suppression = message.skipSuppression;

  if (message.unsubscribe !== undefined) {
    const u: Record<string, unknown> = {};
    if (message.unsubscribe.url !== undefined) u.url = message.unsubscribe.url;
    if (message.unsubscribe.mailto !== undefined) u.mailto = message.unsubscribe.mailto;
    body.unsubscribe = u;
  }

  if (message.tracking !== undefined) {
    const t: Record<string, unknown> = {};
    if (message.tracking.opens !== undefined) t.opens = message.tracking.opens;
    if (message.tracking.clicks !== undefined) t.clicks = message.tracking.clicks;
    if (message.tracking.baseUrl !== undefined) t.base_url = message.tracking.baseUrl;
    body.tracking = t;
  }

  if (ctx.async) body.async = true;

  return body;
}
