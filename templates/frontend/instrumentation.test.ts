// @vitest-environment node
import { afterEach, describe, expect, it, vi } from "vitest";
import { onRequestError } from "./instrumentation";

const context = {
  routerKind: "App Router",
  routePath: "/login",
  routeType: "render",
  revalidateReason: undefined,
} as const;

describe("onRequestError", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("logs the error with the request id", async () => {
    const log = vi.spyOn(console, "error").mockImplementation(() => {});
    const error = Object.assign(new Error("boom"), { digest: "d1" });

    await onRequestError(
      error,
      {
        path: "/login?token=secret",
        method: "GET",
        headers: { "x-request-id": "edge-123" },
      },
      context,
    );

    expect(log).toHaveBeenCalledWith("request error", {
      request_id: "edge-123",
      method: "GET",
      path: "/login",
      route: "/login",
      message: "boom",
      digest: "d1",
    });
  });

  it("logs a null request id when the header is missing", async () => {
    const log = vi.spyOn(console, "error").mockImplementation(() => {});

    await onRequestError(
      "not an Error",
      { path: "/", method: "GET", headers: {} },
      context,
    );

    expect(log).toHaveBeenCalledWith(
      "request error",
      expect.objectContaining({
        request_id: null,
        message: "not an Error",
        digest: undefined,
      }),
    );
  });
});
