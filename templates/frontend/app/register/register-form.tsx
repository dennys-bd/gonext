"use client";

import { Button, PasswordInput, Stack, Text, TextInput } from "@mantine/core";
import { useActionState } from "react";
import { register } from "./actions";

// Mirrors domain.MinPasswordLength in backend/users/domain/user.go; change both.
const MIN_PASSWORD_LENGTH = 8;

export function RegisterForm() {
  const [state, action, pending] = useActionState(register, {});

  return (
    <form action={action}>
      <Stack maw={360}>
        <TextInput
          name="email"
          type="email"
          label="Email"
          autoComplete="email"
          defaultValue={state.email}
          required
        />
        <PasswordInput
          name="password"
          label="Password"
          autoComplete="new-password"
          minLength={MIN_PASSWORD_LENGTH}
          required
        />
        <PasswordInput
          name="confirmPassword"
          label="Confirm password"
          autoComplete="new-password"
          minLength={MIN_PASSWORD_LENGTH}
          required
        />
        {state.error && (
          <Text c="red" role="alert">
            {state.error}
          </Text>
        )}
        <Button type="submit" loading={pending}>
          Create account
        </Button>
      </Stack>
    </form>
  );
}
