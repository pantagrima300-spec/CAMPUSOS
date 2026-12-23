import { z } from "zod";

/**
 * Academic Command Center contracts (Phase 2). Everything is entered by the student
 * and is a personal record, never an official one. Rules mirror the Go API.
 */

const optionalText = (max: number) =>
  z
    .string()
    .trim()
    .max(max, `Use at most ${max} characters`)
    .transform((v) => (v === "" ? null : v))
    .nullable();

export const SLOT_KINDS = ["lecture", "lab", "tutorial", "other"] as const;
export const EXAM_KINDS = ["quiz", "midterm", "endterm", "practical", "other"] as const;
export const ASSIGNMENT_STATUSES = ["todo", "in_progress", "done"] as const;
export const ATTENDANCE_STATUSES = ["present", "absent", "cancelled"] as const;
export const DEFAULT_ATTENDANCE_TARGET = 75;

const hhmm = z.string().regex(/^([01]\d|2[0-3]):[0-5]\d$/, "Use HH:MM, 24-hour");
const id = z.guid("Choose a subject"); // any UUID shape, like the API

// ---- inputs ----

export const subjectInputSchema = z.object({
  name: z.string().trim().min(1, "Enter a name").max(120, "Use at most 120 characters"),
  code: optionalText(24),
  semester: z.number().int("Whole number").min(1, "Choose a semester").max(24, "At most 24"),
  credits: z.number().min(0).max(40, "At most 40").nullable(),
  colour: z.string().regex(/^#[0-9a-fA-F]{6}$/, "Use a hex colour such as #4f46e5"),
  attendance_target: z.number().int("Whole number").min(1, "At least 1").max(100, "At most 100"),
});
export type SubjectInput = z.infer<typeof subjectInputSchema>;

export const slotInputSchema = z
  .object({
    subject_id: id,
    day_of_week: z.number().int().min(1).max(7),
    start_time: hhmm,
    end_time: hhmm,
    room: optionalText(60),
    kind: z.enum(SLOT_KINDS),
  })
  .refine((s) => !hhmm.safeParse(s.start_time).success || !hhmm.safeParse(s.end_time).success || s.end_time > s.start_time, {
    path: ["end_time"],
    message: "Must be after the start time",
  });
export type SlotInput = z.infer<typeof slotInputSchema>;

export const assignmentInputSchema = z.object({
  subject_id: id,
  title: z.string().trim().min(1, "Enter a title").max(200, "Use at most 200 characters"),
  notes: optionalText(4000),
  due_at: z.string().datetime({ offset: true, message: "Enter a due date and time" }),
  status: z.enum(ASSIGNMENT_STATUSES),
});
export type AssignmentInput = z.infer<typeof assignmentInputSchema>;

export const examInputSchema = z
  .object({
    subject_id: id,
    title: z.string().trim().min(1, "Enter a title").max(200, "Use at most 200 characters"),
    kind: z.enum(EXAM_KINDS),
    starts_at: z.string().datetime({ offset: true, message: "Enter a date and time" }),
    duration_minutes: z.number().int().min(1).max(1440).nullable(),
    location: optionalText(120),
    syllabus_notes: optionalText(4000),
    max_marks: z.number().positive("Must be greater than 0").nullable(),
    marks_obtained: z.number().min(0, "Cannot be negative").nullable(),
  })
  .superRefine((e, ctx) => {
    if (e.marks_obtained === null) return;
    if (e.max_marks === null) ctx.addIssue({ code: "custom", path: ["marks_obtained"], message: "Enter the maximum marks first" });
    else if (e.marks_obtained > e.max_marks) ctx.addIssue({ code: "custom", path: ["marks_obtained"], message: "Cannot exceed the maximum marks" });
  });
export type ExamInput = z.infer<typeof examInputSchema>;

export const attendanceInputSchema = z.object({
  subject_id: id,
  on_date: z.string().regex(/^\d{4}-\d{2}-\d{2}$/, "Use YYYY-MM-DD"),
  status: z.enum(ATTENDANCE_STATUSES),
});
export type AttendanceInput = z.infer<typeof attendanceInputSchema>;

// ---- responses ----

export const subjectSchema = z.object({
  id: z.string(),
  name: z.string(),
  code: z.string().nullable(),
  semester: z.number(),
  credits: z.number().nullable(),
  colour: z.string(),
  attendance_target: z.number(),
});
export type Subject = z.infer<typeof subjectSchema>;

export const slotSchema = z.object({
  id: z.string(),
  subject_id: z.string(),
  day_of_week: z.number(),
  start_time: z.string(),
  end_time: z.string(),
  room: z.string().nullable(),
  kind: z.enum(SLOT_KINDS),
});
export type Slot = z.infer<typeof slotSchema>;

export const assignmentSchema = z.object({
  id: z.string(),
  subject_id: z.string(),
  title: z.string(),
  notes: z.string().nullable(),
  due_at: z.string(),
  status: z.enum(ASSIGNMENT_STATUSES),
  completed_at: z.string().nullable(),
});
export type Assignment = z.infer<typeof assignmentSchema>;

export const examSchema = z.object({
  id: z.string(),
  subject_id: z.string(),
  title: z.string(),
  kind: z.enum(EXAM_KINDS),
  starts_at: z.string(),
  duration_minutes: z.number().nullable(),
  location: z.string().nullable(),
  syllabus_notes: z.string().nullable(),
  max_marks: z.number().nullable(),
  marks_obtained: z.number().nullable(),
});
export type Exam = z.infer<typeof examSchema>;

export const attendanceRecordSchema = z.object({
  id: z.string(),
  subject_id: z.string(),
  on_date: z.string(),
  status: z.enum(ATTENDANCE_STATUSES),
});
export type AttendanceRecord = z.infer<typeof attendanceRecordSchema>;

export const attendanceSummarySchema = z.object({
  subject_id: z.string(),
  name: z.string(),
  colour: z.string(),
  target: z.number(),
  present: z.number(),
  absent: z.number(),
  cancelled: z.number(),
  /** null until at least one class has been held (cancelled classes do not count). */
  percent: z.number().nullable(),
  status: z.enum(["no_data", "safe", "at_edge", "below"]),
  can_miss: z.number(),
  must_attend: z.number().nullable(),
});
export type AttendanceSummary = z.infer<typeof attendanceSummarySchema>;

export const todayClassSchema = slotSchema.extend({
  subject_name: z.string(),
  subject_colour: z.string(),
  marked: z.enum(ATTENDANCE_STATUSES).nullable(),
});
export type TodayClass = z.infer<typeof todayClassSchema>;

export const overviewSchema = z.object({
  date: z.string(),
  today_classes: z.array(todayClassSchema),
  assignments: z.array(assignmentSchema),
  exams: z.array(examSchema),
  attendance: z.array(attendanceSummarySchema),
  subject_count: z.number(),
});
export type Overview = z.infer<typeof overviewSchema>;

export const WEEKDAYS = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"] as const;
