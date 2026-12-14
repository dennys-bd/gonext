"use server";

import { redirect } from "next/navigation";
import { api } from "@/lib/api";

// email is echoed back so a failed submit does not wipe what the user typed.
export type RegisterState = { error?: string; email?: string };

export async function register(
  _prev: RegisterState,
  formData: FormData,
): Promise<RegisterState> {
  const email = String(formData.get("email") ?? "");
  const password = String(formData.get("password") ?? "");
  if (password !== String(formData.get("confirmPassword") ?? "")) {
    return { error: "Passwords do not match", email };
  }

  const { error } = await api.users.registerUser({ body: { email, password } });
  if (error) {
    return { error: error.detail ?? "Could not create the account", email };
  }
  redirect("/login?registered=1");
}
