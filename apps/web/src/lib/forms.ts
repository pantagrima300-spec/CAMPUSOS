import { ApiRequestError } from "./http";

// Pure helpers live in the shared contracts package so web and mobile behave identically.
export { localToIso, numOrNull, validate, type FieldErrors } from "@campusos/api-contracts";
import type { FieldErrors } from "@campusos/api-contracts";

/** Turns a failed request into field errors and/or a banner message. */
export function describeError(e: unknown): { fields: FieldErrors; banner: string | null } {
  if (e instanceof ApiRequestError) {
    const fields = Object.fromEntries(Object.entries(e.fields).map(([k, v]) => [k, v.charAt(0).toUpperCase() + v.slice(1)]));
    return { fields, banner: Object.keys(fields).length ? null : e.message };
  }
  return { fields: {}, banner: "Something went wrong. Please try again." };
}
