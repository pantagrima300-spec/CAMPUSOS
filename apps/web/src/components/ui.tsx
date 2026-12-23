import type React from "react";
import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode } from "react";
import { forwardRef, useId } from "react";
import { useTheme } from "../lib/theme";
import { IconMoon, IconSun } from "./icons";

export function Button({ variant = "primary", className = "", ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "secondary" }) {
  const styles =
    variant === "primary"
      ? "bg-brand-600 text-white hover:bg-brand-hover"
      : "border border-line bg-panel text-ink hover:bg-soft";
  return (
    <button
      {...rest}
      className={`inline-flex min-h-10 items-center justify-center rounded-lg px-4 py-2 text-sm font-bold disabled:cursor-not-allowed disabled:opacity-50 ${styles} ${className}`}
    />
  );
}

interface FieldProps extends InputHTMLAttributes<HTMLInputElement> {
  label: string;
  error?: string | undefined;
  hint?: string;
}

/** Labelled input wired for screen readers: label, hint and error are all announced. */
export const Field = forwardRef<HTMLInputElement, FieldProps>(function Field({ label, error, hint, id, ...rest }, ref) {
  const autoId = useId();
  const inputId = id ?? autoId;
  const describedBy = [hint ? `${inputId}-hint` : "", error ? `${inputId}-err` : ""].filter(Boolean).join(" ") || undefined;
  return (
    <div>
      <label htmlFor={inputId} className="block text-sm font-bold text-ink">
        {label}
      </label>
      <input
        ref={ref}
        id={inputId}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className="mt-1 block w-full rounded-lg border border-line bg-soft px-3 py-2 text-sm text-ink placeholder:text-ink-muted aria-[invalid=true]:border-danger"
        {...rest}
      />
      {hint && (
        <p id={`${inputId}-hint`} className="mt-1 text-xs text-ink-muted">
          {hint}
        </p>
      )}
      {error && (
        <p id={`${inputId}-err`} className="mt-1 text-xs font-medium text-danger">
          {error}
        </p>
      )}
    </div>
  );
});

export function ErrorBanner({ children }: { children: ReactNode }) {
  return (
    <p role="alert" className="rounded-lg bg-danger-bg px-3 py-2 text-sm font-medium text-danger">
      {children}
    </p>
  );
}

export function AuthLayout({ title, subtitle, children }: { title: string; subtitle: string; children: ReactNode }) {
  const { theme, toggle } = useTheme();
  const dark = theme === "dark";
  return (
    <main className="mx-auto flex min-h-screen max-w-md flex-col justify-center px-4 py-10">
      <div className="flex items-center justify-between">
        <p className="font-display text-xl font-extrabold tracking-[-.05em]">
          Campus<span className="text-brand">OS</span>
        </p>
        <button type="button" onClick={toggle} aria-label={dark ? "Switch to light theme" : "Switch to dark theme"} className="grid size-11 place-items-center rounded-lg text-muted hover:bg-soft">
          {dark ? <IconSun /> : <IconMoon />}
        </button>
      </div>
      <h1 className="mt-4 text-3xl font-extrabold tracking-tight">{title}</h1>
      <p className="mt-1 text-sm text-ink-muted">{subtitle}</p>
      <div className="mt-6 rounded-card border border-line bg-panel p-6 shadow-card">{children}</div>
    </main>
  );
}

/** Page heading used across the app: eyebrow trail, display title, optional subtitle and actions. */
export function PageHeader({ eyebrow, title, subtitle, actions }: { eyebrow?: string; title: string; subtitle?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="mb-5 flex flex-wrap items-end justify-between gap-3">
      <div className="min-w-0">
        {eyebrow && <div className="mb-2 text-xs font-extrabold tracking-[.13em] text-brand uppercase">{eyebrow}</div>}
        <h1 className="text-[31px] leading-tight font-extrabold tracking-[-.055em] sm:text-[36px]">{title}</h1>
        {subtitle && <p className="mt-1.5 max-w-3xl text-sm text-muted">{subtitle}</p>}
      </div>
      {actions}
    </div>
  );
}

/** Pill-style section tabs (Academics, Planner). */
export function pillClass(isActive: boolean) {
  return `inline-flex min-h-10 items-center rounded-lg px-3.5 text-sm font-bold ${isActive ? "bg-tint text-brand" : "border border-line bg-panel text-muted hover:bg-soft hover:text-ink"}`;
}

interface SelectProps extends React.SelectHTMLAttributes<HTMLSelectElement> {
  label: string;
  error?: string | undefined;
  children: ReactNode;
}

export function Select({ label, error, id, children, ...rest }: SelectProps) {
  const autoId = useId();
  const selectId = id ?? autoId;
  return (
    <div>
      <label htmlFor={selectId} className="block text-sm font-bold text-ink">
        {label}
      </label>
      <select
        id={selectId}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${selectId}-err` : undefined}
        className="mt-1 block w-full rounded-lg border border-line bg-soft px-3 py-2 text-sm text-ink aria-[invalid=true]:border-danger"
        {...rest}
      >
        {children}
      </select>
      {error && (
        <p id={`${selectId}-err`} className="mt-1 text-xs font-medium text-danger">
          {error}
        </p>
      )}
    </div>
  );
}

export function Card({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <div className={`rounded-card border border-line bg-panel p-5 shadow-card ${className}`}>{children}</div>;
}

export function EmptyState({ children }: { children: ReactNode }) {
  return <p className="rounded-card border border-dashed border-line bg-panel px-4 py-6 text-center text-sm text-ink-muted">{children}</p>;
}
