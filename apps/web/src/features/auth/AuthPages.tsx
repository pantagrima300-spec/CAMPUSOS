import { zodResolver } from "@hookform/resolvers/zod";
import { loginRequestSchema, registerRequestSchema, type LoginRequest, type RegisterRequest } from "@campusos/api-contracts";
import { useState } from "react";
import { useForm, type FieldValues, type Path, type UseFormSetError } from "react-hook-form";
import { Link, useNavigate } from "react-router-dom";
import type { z } from "zod";
import { AuthLayout, Button, ErrorBanner, Field } from "../../components/ui";
import { ApiRequestError } from "../../lib/http";
import { useAuth } from "./AuthProvider";

/** Copies server-side field errors onto the form; returns a banner message otherwise. */
export function applyServerError<T extends FieldValues>(e: unknown, setError: UseFormSetError<T>): string | null {
  if (!(e instanceof ApiRequestError)) return "Something went wrong. Please try again.";
  const entries = Object.entries(e.fields);
  if (entries.length === 0) return e.message;
  for (const [name, message] of entries) setError(name as Path<T>, { type: "server", message });
  return null;
}

export function LoginPage() {
  const { signIn } = useAuth();
  const navigate = useNavigate();
  const [banner, setBanner] = useState<string | null>(null);
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<z.input<typeof loginRequestSchema>, unknown, LoginRequest>({ resolver: zodResolver(loginRequestSchema) });

  const onSubmit = handleSubmit(async (values) => {
    setBanner(null);
    try {
      await signIn(values);
      navigate("/", { replace: true });
    } catch (e) {
      setBanner(applyServerError(e, setError));
    }
  });

  return (
    <AuthLayout title="Welcome back" subtitle="Sign in to your CampusOS workspace.">
      <form onSubmit={onSubmit} noValidate className="space-y-4">
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <Field label="Email" type="email" autoComplete="email" error={errors.email?.message} {...register("email")} />
        <Field label="Password" type="password" autoComplete="current-password" error={errors.password?.message} {...register("password")} />
        <Button type="submit" disabled={isSubmitting} className="w-full">
          {isSubmitting ? "Signing in…" : "Sign in"}
        </Button>
      </form>
      <p className="mt-4 text-center text-sm text-ink-muted">
        New here?{" "}
        <Link to="/register" className="font-semibold text-brand-700 underline">
          Create an account
        </Link>
      </p>
    </AuthLayout>
  );
}

export function RegisterPage() {
  const { signUp } = useAuth();
  const navigate = useNavigate();
  const [banner, setBanner] = useState<string | null>(null);
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<z.input<typeof registerRequestSchema>, unknown, RegisterRequest>({ resolver: zodResolver(registerRequestSchema) });

  const onSubmit = handleSubmit(async (values) => {
    setBanner(null);
    try {
      await signUp(values);
      navigate("/onboarding", { replace: true });
    } catch (e) {
      setBanner(applyServerError(e, setError));
    }
  });

  return (
    <AuthLayout title="Create your workspace" subtitle="No university approval needed. You bring your own information; CampusOS helps you organise it.">
      <form onSubmit={onSubmit} noValidate className="space-y-4">
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <Field label="Name" autoComplete="name" error={errors.display_name?.message} {...register("display_name")} />
        <Field label="Email" type="email" autoComplete="email" error={errors.email?.message} {...register("email")} />
        <Field
          label="Password"
          type="password"
          autoComplete="new-password"
          hint="At least 10 characters. A few random words work well."
          error={errors.password?.message}
          {...register("password")}
        />
        <Button type="submit" disabled={isSubmitting} className="w-full">
          {isSubmitting ? "Creating account…" : "Create account"}
        </Button>
      </form>
      <p className="mt-4 text-center text-sm text-ink-muted">
        Already have an account?{" "}
        <Link to="/login" className="font-semibold text-brand-700 underline">
          Sign in
        </Link>
      </p>
    </AuthLayout>
  );
}
