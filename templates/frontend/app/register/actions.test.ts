import { redirect } from "next/navigation";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/lib/api";
import { register } from "./actions";

vi.mock("next/navigation", () => ({ redirect: vi.fn() }));
vi.mock("@/lib/api", () => ({
  api: { users: { registerUser: vi.fn() } },
}));

const registerUser = vi.mocked(api.users.registerUser);

function form(email: string, password: string, confirm = password): FormData {
  const data = new FormData();
  data.set("email", email);
  data.set("password", password);
  data.set("confirmPassword", confirm);
  return data;
}

function failure(status: number, detail: string) {
  return {
    data: undefined,
    error: { detail, status },
    request: new Request("http://localhost"),
    response: new Response(null, { status }),
  };
}

afterEach(() => {
  vi.clearAllMocks();
});

describe("register", () => {
  it("sends the credentials and redirects to the login page on success", async () => {
    registerUser.mockResolvedValue({
      data: {},
      error: undefined,
      request: new Request("http://localhost"),
      response: new Response(null, { status: 202 }),
    } as Awaited<ReturnType<typeof api.users.registerUser>>);

    await register({}, form("ada@example.com", "hunter22"));

    expect(registerUser).toHaveBeenCalledWith({
      body: { email: "ada@example.com", password: "hunter22" },
    });
    expect(redirect).toHaveBeenCalledWith("/login?registered=1");
  });

  it.each([
    [409, "email already registered"],
    [400, "password too short"],
  ])("returns the backend's error detail on %i", async (status, detail) => {
    registerUser.mockResolvedValue(
      failure(status, detail) as Awaited<
        ReturnType<typeof api.users.registerUser>
      >,
    );

    const state = await register({}, form("ada@example.com", "hunter22"));

    expect(state).toEqual({ error: detail, email: "ada@example.com" });
    expect(redirect).not.toHaveBeenCalled();
  });

  it("falls back to a generic error when the backend sends no detail", async () => {
    registerUser.mockResolvedValue({
      ...failure(500, ""),
      error: { status: 500 },
    } as Awaited<ReturnType<typeof api.users.registerUser>>);

    const state = await register({}, form("ada@example.com", "hunter22"));

    expect(state).toEqual({
      error: "Could not create the account",
      email: "ada@example.com",
    });
  });

  it("rejects mismatched passwords without calling the API", async () => {
    const state = await register({}, form("ada@example.com", "hunter22", "x"));

    expect(state).toEqual({
      error: "Passwords do not match",
      email: "ada@example.com",
    });
    expect(registerUser).not.toHaveBeenCalled();
  });
});
