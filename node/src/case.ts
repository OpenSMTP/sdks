/**
 * snake_case ↔ camelCase conversion for response payloads.
 *
 * Responses from the engine are pure data structures, so a deep recursive
 * conversion is safe. Requests are built explicitly by the client (never with
 * this) because a request carries a `headers` map whose keys are real email
 * header names and must survive verbatim.
 */

function snakeToCamel(key: string): string {
  return key.replace(/_([a-z0-9])/g, (_, c: string) => c.toUpperCase());
}

/** Recursively convert every object key from snake_case to camelCase. */
export function camelizeKeys<T = unknown>(value: unknown): T {
  if (Array.isArray(value)) {
    return value.map((v) => camelizeKeys(v)) as unknown as T;
  }
  if (value !== null && typeof value === 'object') {
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(value as Record<string, unknown>)) {
      out[snakeToCamel(k)] = camelizeKeys(v);
    }
    return out as T;
  }
  return value as T;
}
