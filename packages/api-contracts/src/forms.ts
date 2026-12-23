import type { ZodType } from "zod";
import type { AttendanceSummary } from "./academics";

/** Client-side form helpers shared by web and mobile. Pure: no network or UI imports. */

export type FieldErrors = Record<string, string>;

/** Validates form values; returns parsed data or one message per field (first issue wins). */
export function validate<T>(schema: ZodType<T>, values: unknown): { data: T; errors?: undefined } | { data?: undefined; errors: FieldErrors } {
  const r = schema.safeParse(values);
  if (r.success) return { data: r.data };
  const errors: FieldErrors = {};
  for (const issue of r.error.issues) {
    const key = String(issue.path[0] ?? "form");
    errors[key] ??= issue.message;
  }
  return { errors };
}

/** "" becomes null, otherwise the number (NaN is kept so validation rejects it). */
export const numOrNull = (s: string): number | null => (s.trim() === "" ? null : Number(s));

/** A datetime-local value ("2026-03-01T09:00", local time) to an ISO instant; "" if invalid. */
export function localToIso(v: string): string {
  if (!v) return "";
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? "" : d.toISOString();
}

/** Separate local date (YYYY-MM-DD) and time (HH:MM) fields to an ISO instant; "" if either is malformed. */
export function dateAndTimeToIso(date: string, time: string): string {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || !/^([01]\d|2[0-3]):[0-5]\d$/.test(time)) return "";
  const d = new Date(`${date}T${time}:00`);
  // new Date rolls 2026-02-31 over to March; reject that instead of silently moving the deadline.
  if (Number.isNaN(d.getTime()) || d.getDate() !== Number(date.slice(8, 10))) return "";
  return d.toISOString();
}

/** The student's local calendar date as YYYY-MM-DD. */
export function localDate(d: Date = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** Shifts a YYYY-MM-DD date by whole days (calendar arithmetic, not 24h blocks, so DST cannot skip a day). */
export function addDays(date: string, days: number): string {
  const [y, m, d] = date.split("-").map(Number) as [number, number, number];
  return localDate(new Date(y, m - 1, d + days));
}

/** Plain-language reading of an attendance summary. The arithmetic is done by the API. */
export function describeStanding(s: AttendanceSummary): string {
  if (s.status === "no_data") return "No classes recorded yet.";
  if (s.status === "below") {
    return s.must_attend === null
      ? `Below your ${s.target}% target, and it cannot be reached with future classes.`
      : `Below your ${s.target}% target. Attending the next ${s.must_attend} ${s.must_attend === 1 ? "class" : "classes"} in a row gets you back to it.`;
  }
  if (s.status === "at_edge") return `At your ${s.target}% target. Missing the next class would drop you below it.`;
  return `You can miss ${s.can_miss} more ${s.can_miss === 1 ? "class" : "classes"} and stay at or above ${s.target}%.`;
}

export const formatPercent = (p: number | null): string => (p === null ? "–" : `${(Math.round(p * 10) / 10).toFixed(1)}%`);
