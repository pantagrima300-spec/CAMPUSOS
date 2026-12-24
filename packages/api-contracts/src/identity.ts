import { z } from "zod";

/** Identity, catalog and workspace contracts (Phase 1). See docs/api-spec.md. */

// ---- validation rules shared by clients and mirrored by the API ----

export const PASSWORD_MIN = 8;
export const PASSWORD_MAX = 128;

/** "2025-26": four-digit start year, then the last two digits of the next year. */
export function isValidAcademicYear(s: string): boolean {
  const m = /^(\d{4})-(\d{2})$/.exec(s);
  if (!m) return false;
  const start = Number(m[1]);
  return start >= 2000 && start <= 2100 && Number(m[2]) === (start + 1) % 100;
}

/**
 * Suggests the academic year containing `now`, assuming a July-to-June year.
 * Only a default: students can change it, since calendars differ by university.
 */
export function suggestAcademicYear(now: Date = new Date()): string {
  const start = now.getMonth() >= 6 ? now.getFullYear() : now.getFullYear() - 1; // month 6 = July
  const year = `${start}-${String((start + 1) % 100).padStart(2, "0")}`;
  return isValidAcademicYear(year) ? year : "";
}

export const emailField = z.string().trim().toLowerCase().email("Enter a valid email address").max(254);
export const passwordField = z
  .string()
  .min(PASSWORD_MIN, `Use at least ${PASSWORD_MIN} characters`)
  .max(PASSWORD_MAX, `Use at most ${PASSWORD_MAX} characters`);
export const displayNameField = z.string().trim().min(1, "Enter your name").max(80, "Use at most 80 characters");

// ---- requests ----

export const registerRequestSchema = z.object({
  email: emailField,
  password: passwordField,
  display_name: displayNameField,
});
export type RegisterRequest = z.infer<typeof registerRequestSchema>;

export const loginRequestSchema = z.object({
  email: emailField,
  password: z.string().min(1, "Enter your password"),
});
export type LoginRequest = z.infer<typeof loginRequestSchema>;

export const workspaceInputSchema = z.object({
  university_id: z.string().uuid("Choose a university"),
  department_id: z.string().uuid().nullable(),
  programme_id: z.string().uuid().nullable(),
  semester: z.number().int().min(1, "Choose a semester").max(24),
  academic_year: z.string().refine(isValidAcademicYear, "Use the format 2025-26"),
});
export type WorkspaceInput = z.infer<typeof workspaceInputSchema>;

// ---- responses ----

export const userSchema = z.object({
  id: z.string(),
  email: z.string(),
  display_name: z.string(),
});
export type User = z.infer<typeof userSchema>;

/** Web clients receive the refresh token as an HttpOnly cookie, so it is absent there. */
export const sessionSchema = z.object({
  user: userSchema,
  access_token: z.string(),
  expires_in: z.number(),
  refresh_token: z.string().optional(),
});
export type Session = z.infer<typeof sessionSchema>;

export const refSchema = z.object({ id: z.string(), name: z.string() });

export const workspaceSchema = z.object({
  university: refSchema,
  department: refSchema.nullable(),
  programme: refSchema.nullable(),
  semester: z.number(),
  academic_year: z.string(),
});
export type Workspace = z.infer<typeof workspaceSchema>;

export const profileSchema = z.object({
  user: userSchema,
  /** null until onboarding is completed. Self-reported, not an official record. */
  workspace: workspaceSchema.nullable(),
});
export type Profile = z.infer<typeof profileSchema>;

export const universitySchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  country: z.string().optional(),
  state: z.string().optional(),
  source: z.enum(["seed", "student", "wikidata", "open_data"]),
  /** The name was reviewed. This never means an institutional partnership. */
  verified: z.boolean(),
});
export type University = z.infer<typeof universitySchema>;
export const universityListSchema = z.object({ items: z.array(universitySchema), truncated: z.boolean().optional() });
export const placeListSchema = z.object({ items: z.array(z.object({ name: z.string(), count: z.number() })) });
export type Place = z.infer<typeof placeListSchema>["items"][number];

export const departmentSchema = z.object({ id: z.string(), university_id: z.string(), name: z.string() });
export type Department = z.infer<typeof departmentSchema>;

export const programmeSchema = z.object({
  id: z.string(),
  university_id: z.string(),
  department_id: z.string(),
  name: z.string(),
  duration_terms: z.number().optional(),
});
export type Programme = z.infer<typeof programmeSchema>;

export const listOf = <T extends z.ZodTypeAny>(item: T) => z.object({ items: z.array(item) });

// ---- programme taxonomy (curated suggestions, never an official register) ----

export const taxonomySchema = z.object({
  levels: z.array(
    z.object({
      key: z.string(),
      label: z.string(),
      programmes: z.array(z.object({ name: z.string(), group: z.string() })),
    }),
  ),
  groups: z.record(z.string(), z.array(z.string())),
  statement: z.string(),
});
export type Taxonomy = z.infer<typeof taxonomySchema>;

// ---- account deletion (Phase 8) ----

export const accountDeletedSchema = z.object({
  deleted: z.literal(true),
  rooms_handed_over: z.number(),
  rooms_deleted: z.number(),
  statement: z.string(),
});
export type AccountDeleted = z.infer<typeof accountDeletedSchema>;
