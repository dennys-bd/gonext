// The id that correlates one request across Next and the Go backend. Shared
// by proxy.ts, which assigns it, and api-client.ts, which forwards it.
export const REQUEST_ID_HEADER = "x-request-id";

// Mirrors requestIDPattern in github.com/dennys-bd/gonext/core/logging, which
// replaces any id that does not match it.
const REQUEST_ID_PATTERN = /^[A-Za-z0-9._:-]{1,128}$/;

export function isValidRequestId(
  value: string | null | undefined,
): value is string {
  return typeof value === "string" && REQUEST_ID_PATTERN.test(value);
}

export function requestIdFrom(value: string | null | undefined): string {
  return isValidRequestId(value) ? value : crypto.randomUUID();
}
