/**
 * opensmtp - the universal local mail engine for Node.js.
 *
 * ```ts
 * import { OpenSMTP } from 'opensmtp';
 *
 * const mail = new OpenSMTP({ from: 'noreply@acme.com' });
 * await mail.send({ to: 'user@example.com', subject: 'Hi', htmlBody: '<b>Hi</b>' });
 * ```
 */

export { OpenSMTP } from './client.js';

export {
  OpenSMTPError,
  ValidationError,
  AuthError,
  DNSError,
  ConnectionError,
  TLSError,
  RelayAuthError,
  SMTPTemporaryError,
  SMTPPermanentError,
  DKIMError,
  RateLimitedError,
  SuppressedError,
  TimeoutError,
  InternalError,
  PartialDeliveryError,
  errorFromBody,
} from './errors.js';
export type { ErrorCode, OpenSMTPErrorFields } from './errors.js';

export {
  resolveBinary,
  downloadBinary,
  DEFAULT_CORE_VERSION,
  CORE_REPO,
  platformSlug,
  assetName,
  cachedBinaryPath,
  bundledBinaryPath,
  osToken,
  archToken,
} from './binary.js';
export type { ResolveOptions, DownloadOptions } from './binary.js';

export { runCli } from './cli.js';

export { ENV_MAP, buildEnv } from './config.js';

export type {
  Attachment,
  ErrorBody,
  Health,
  InlineImage,
  Job,
  JobFilter,
  JobStatus,
  Logger,
  LogFormat,
  LogLevel,
  Message,
  OpenSMTPOptions,
  QueueMode,
  Recipients,
  RejectedRecipient,
  RelayTLS,
  RenderResult,
  SendResult,
  Strategy,
  SuppressionEntry,
  TLSInfo,
  TLSPolicy,
  Tracking,
  Unsubscribe,
  Version,
} from './types.js';
