import { describe, expect, it, vi } from "vitest";
import { render, screen } from "../../test-utils";
import LoginPage from "./page";

vi.mock("./actions", () => ({ login: vi.fn() }));

const alertText = /Account created/;

describe("LoginPage", () => {
  it("shows the confirmation alert after registering", async () => {
    render(
      await LoginPage({ searchParams: Promise.resolve({ registered: "1" }) }),
    );

    expect(screen.getByRole("alert")).toHaveTextContent(alertText);
  });

  it("shows no alert otherwise", async () => {
    render(await LoginPage({ searchParams: Promise.resolve({}) }));

    expect(screen.queryByText(alertText)).toBeNull();
  });

  it("links to the registration page", async () => {
    render(await LoginPage({ searchParams: Promise.resolve({}) }));

    expect(
      screen.getByRole("link", { name: "Create an account" }),
    ).toHaveAttribute("href", "/register");
  });
});
