import { describe, expect, it, vi } from "vitest";
import { render, screen } from "../../test-utils";
import RegisterPage from "./page";

vi.mock("./actions", () => ({ register: vi.fn() }));

describe("RegisterPage", () => {
  it("renders the heading, the form and a link back to login", () => {
    render(<RegisterPage />);

    expect(
      screen.getByRole("heading", { level: 1, name: "Create an account" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Create account" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Already have an account? Log in" }),
    ).toHaveAttribute("href", "/login");
  });
});
