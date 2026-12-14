// Next has no per-request access log in production; this is the one Next log
// line that carries the request id, so a failed render or action can be
// matched to the Go lines logged under the same id.
import type { Instrumentation } from "next";
import { REQUEST_ID_HEADER } from "./lib/request-id";

function firstValue(value: string | string[] | undefined): string | null {
  return (Array.isArray(value) ? value[0] : value) ?? null;
}

function digestOf(error: unknown): string | undefined {
  if (typeof error === "object" && error !== null && "digest" in error) {
    return String(error.digest);
  }
  return undefined;
}

export const onRequestError: Instrumentation.onRequestError = (
  error,
  request,
  context,
) => {
  console.error("request error", {
    request_id: firstValue(request.headers[REQUEST_ID_HEADER]),
    method: request.method,
    // Query strings can carry secrets (reset tokens, OAuth codes); log the pathname only.
    path: request.path.split("?")[0],
    route: context.routePath,
    message: error instanceof Error ? error.message : String(error),
    digest: digestOf(error),
  });
};
