import type { ZodType } from "zod";
import type { AttendanceSummary } from "./academics";


export type FieldErrors = Record<string, string>;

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

export const numOrNull = (s: string): number | null => (s.trim() === "" ? null : Number(s));

export function localToIso(v: string): string {
  if (!v) return "";
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? "" : d.toISOString();
}

export function dateAndTimeToIso(date: string, time: string): string {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || !/^([01]\d|2[0-3]):[0-5]\d$/.test(time)) return "";
  const d = new Date(`${date}T${time}:00`);
  if (Number.isNaN(d.getTime()) || d.getDate() !== Number(date.slice(8, 10))) return "";
  return d.toISOString();
}

export function localDate(d: Date = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function addDays(date: string, days: number): string {
  const [y, m, d] = date.split("-").map(Number) as [number, number, number];
  return localDate(new Date(y, m - 1, d + days));
}

export function describeStanding(s: AttendanceSummary): string {
  if (s.status === "no_data") return "No classes recorded yet.";
  if (s.status === "below") {
    return s.must_attend === null
      ? `Below your ${s.target}% target, and it cannot be reached with future classes.`
      : `Below your ${s.target}% target. Attending the next ${s.must_attend} ${s.must_attend === 1 ? "class" : "classes"} in a row gets you back to it.`;
  }
  if (s.status === "at_edge") {
    return s.percent !== null && s.percent > s.target
      ? `Above your ${s.target}% target, but missing the next class would drop you below it.`
      : `At your ${s.target}% target. Missing the next class would drop you below it.`;
  }
  return `You can miss ${s.can_miss} more ${s.can_miss === 1 ? "class" : "classes"} and stay at or above ${s.target}%.`;
}

export const formatPercent = (p: number | null): string => (p === null ? "–" : `${(Math.round(p * 10) / 10).toFixed(1)}%`);
