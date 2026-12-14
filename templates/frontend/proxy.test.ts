// @vitest-environment node
import { NextRequest } from "next/server";
import { describe, expect, it } from "vitest";
import { proxy } from "./proxy";

const UUID =
  /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

// NextResponse.next({ request: { headers } }) hands overridden request
// headers to Next under this prefix; it is what headers() reads downstream.
function forwardedId(response: Response): string | null {
  return response.headers.get("x-middleware-request-x-request-id");
}

function run(headers: Record<string, string>): Response {
  return proxy(new NextRequest("http://localhost/", { headers }));
}

describe("proxy", () => {
  it("reuses a valid incoming request id", () => {
    const response = run({ "x-request-id": "edge-123" });

    expect(response.headers.get("x-request-id")).toBe("edge-123");
    expect(forwardedId(response)).toBe("edge-123");
  });

  it("generates an id when none arrives", () => {
    const response = run({});
    const id = response.headers.get("x-request-id");

    expect(id).toMatch(UUID);
    expect(forwardedId(response)).toBe(id);
  });

  it("replaces an invalid incoming id", () => {
    const response = run({ "x-request-id": "bad id" });
    const id = response.headers.get("x-request-id");

    expect(id).toMatch(UUID);
    expect(forwardedId(response)).toBe(id);
  });
});
