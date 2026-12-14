// Assigns every request one X-Request-ID: reused when an upstream proxy sent a
// valid one, generated otherwise. It is forwarded on the request, so
// lib/api-client.ts relays the same id to Go, and echoed on the response.
import { type NextRequest, NextResponse } from "next/server";
import { REQUEST_ID_HEADER, requestIdFrom } from "./lib/request-id";

export function proxy(request: NextRequest): NextResponse {
  const id = requestIdFrom(request.headers.get(REQUEST_ID_HEADER));
  const headers = new Headers(request.headers);
  headers.set(REQUEST_ID_HEADER, id);

  const response = NextResponse.next({ request: { headers } });
  response.headers.set(REQUEST_ID_HEADER, id);
  return response;
}

export const config = {
  matcher: ["/((?!_next/static|_next/image|favicon.ico).*)"],
};
