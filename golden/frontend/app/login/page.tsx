import { Alert, Anchor, Title } from "@mantine/core";
import { LoginForm } from "./login-form";

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ registered?: string }>;
}) {
  const { registered } = await searchParams;

  return (
    <>
      <Title order={1}>Log in</Title>
      {registered === "1" && (
        <Alert>
          Account created. Check your e-mail to confirm it, then log in.
        </Alert>
      )}
      <LoginForm />
      <Anchor href="/register">Create an account</Anchor>
    </>
  );
}
