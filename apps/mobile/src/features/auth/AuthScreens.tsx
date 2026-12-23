import { loginRequestSchema, registerRequestSchema } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Card, Button, ErrorBanner, Heading, LinkButton, Screen, TextField } from "../../components/ui";
import type { AuthStackParams } from "../../navigation/types";
import { ApiRequestError } from "../../lib/http";
import { useAuth } from "./AuthProvider";

type Errors = Record<string, string>;

/** Maps a failed zod parse to per-field messages (first issue per field). */
function fieldErrors(issues: { path: PropertyKey[]; message: string }[]): Errors {
  const out: Errors = {};
  for (const i of issues) {
    const k = String(i.path[0] ?? "form");
    out[k] ??= i.message;
  }
  return out;
}

/** Splits an API failure into field errors and a banner message. */
export function describeApiError(e: unknown): { fields: Errors; banner: string | null } {
  if (!(e instanceof ApiRequestError)) return { fields: {}, banner: "Something went wrong. Please try again." };
  return Object.keys(e.fields).length > 0 ? { fields: e.fields, banner: null } : { fields: {}, banner: e.message };
}

export function LoginScreen({ navigation }: NativeStackScreenProps<AuthStackParams, "Login">) {
  const { signIn } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit() {
    setBanner(null);
    const parsed = loginRequestSchema.safeParse({ email, password });
    if (!parsed.success) return setErrors(fieldErrors(parsed.error.issues));
    setErrors({});
    setBusy(true);
    try {
      await signIn(parsed.data);
    } catch (e) {
      const d = describeApiError(e);
      setErrors(d.fields);
      setBanner(d.banner);
      setBusy(false);
    }
  }

  return (
    <Screen>
      <Heading eyebrow="CampusOS" title="Welcome back" subtitle="Sign in to your CampusOS workspace." />
      <Card>
        {banner && <ErrorBanner message={banner} />}
        <TextField label="Email" value={email} onChangeText={setEmail} error={errors.email} keyboardType="email-address" autoCapitalize="none" autoComplete="email" textContentType="emailAddress" autoCorrect={false} />
        <TextField label="Password" value={password} onChangeText={setPassword} error={errors.password} secureTextEntry autoComplete="current-password" textContentType="password" onSubmitEditing={() => void submit()} />
        <Button title="Sign in" onPress={() => void submit()} loading={busy} />
      </Card>
      <LinkButton title="New here? Create an account" onPress={() => navigation.navigate("Register")} />
    </Screen>
  );
}

export function RegisterScreen({ navigation }: NativeStackScreenProps<AuthStackParams, "Register">) {
  const { signUp } = useAuth();
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit() {
    setBanner(null);
    const parsed = registerRequestSchema.safeParse({ display_name: name, email, password });
    if (!parsed.success) return setErrors(fieldErrors(parsed.error.issues));
    setErrors({});
    setBusy(true);
    try {
      await signUp(parsed.data);
    } catch (e) {
      const d = describeApiError(e);
      setErrors(d.fields);
      setBanner(d.banner);
      setBusy(false);
    }
  }

  return (
    <Screen>
      <Heading eyebrow="CampusOS" title="Create your workspace" subtitle="No university approval needed. You bring your own information; CampusOS helps you organise it." />
      <Card>
        {banner && <ErrorBanner message={banner} />}
        <TextField label="Name" value={name} onChangeText={setName} error={errors.display_name} autoComplete="name" textContentType="name" />
        <TextField label="Email" value={email} onChangeText={setEmail} error={errors.email} keyboardType="email-address" autoCapitalize="none" autoComplete="email" textContentType="emailAddress" autoCorrect={false} />
        <TextField label="Password" value={password} onChangeText={setPassword} error={errors.password} hint="At least 10 characters. A few random words work well." secureTextEntry autoComplete="new-password" textContentType="newPassword" />
        <Button title="Create account" onPress={() => void submit()} loading={busy} />
      </Card>
      <LinkButton title="Already have an account? Sign in" onPress={() => navigation.navigate("Login")} />
    </Screen>
  );
}
