import { Anchor, Title } from "@mantine/core";
import { RegisterForm } from "./register-form";

export default function RegisterPage() {
  return (
    <>
      <Title order={1}>Create an account</Title>
      <RegisterForm />
      <Anchor href="/login">Already have an account? Log in</Anchor>
    </>
  );
}
