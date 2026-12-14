// @vitest-environment node
import { describe, expect, it } from "vitest";
import { isValidRequestId, requestIdFrom } from "./request-id";

const UUID =
  /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

describe("requestIdFrom", () => {
  it.each([
    "3f2b8c1e-6a4d-4b7e-9c2a-1d5e8f0a7b3c",
    "svc.1:req_2-x",
    "a".repeat(128),
  ])("keeps the valid id %s", (id) => {
    expect(isValidRequestId(id)).toBe(true);
    expect(requestIdFrom(id)).toBe(id);
  });

  it.each([
    null,
    undefined,
    "",
    "a".repeat(129),
    "bad id",
    'bad"id',
  ])("replaces %j with a fresh UUID", (value) => {
    expect(isValidRequestId(value)).toBe(false);
    expect(requestIdFrom(value)).toMatch(UUID);
  });
});
