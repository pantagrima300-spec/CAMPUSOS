import {
  assignmentSchema,
  attendanceRecordSchema,
  attendanceSummarySchema,
  examSchema,
  listOf,
  localDate,
  overviewSchema,
  slotSchema,
  subjectSchema,
  type Assignment,
  type AssignmentInput,
  type AttendanceInput,
  type AttendanceRecord,
  type AttendanceSummary,
  type Exam,
  type ExamInput,
  type Overview,
  type Slot,
  type SlotInput,
  type Subject,
  type SubjectInput,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const P = "/academics";

export const fetchOverview = (signal?: AbortSignal): Promise<Overview> => authedHttp(`${P}/overview?date=${localDate()}`, overviewSchema, { signal });

export const listSubjects = async (signal?: AbortSignal): Promise<Subject[]> => (await authedHttp(`${P}/subjects`, listOf(subjectSchema), { signal })).items;
export const createSubject = (b: SubjectInput): Promise<Subject> => authedHttp(`${P}/subjects`, subjectSchema, { method: "POST", body: b });
export const deleteSubject = (id: string): Promise<void> => authedHttp(`${P}/subjects/${id}`, null, { method: "DELETE" });

export const listSlots = async (signal?: AbortSignal): Promise<Slot[]> => (await authedHttp(`${P}/timetable`, listOf(slotSchema), { signal })).items;
export const createSlot = (b: SlotInput): Promise<Slot> => authedHttp(`${P}/timetable`, slotSchema, { method: "POST", body: b });
export const deleteSlot = (id: string): Promise<void> => authedHttp(`${P}/timetable/${id}`, null, { method: "DELETE" });

export const listAssignments = async (signal?: AbortSignal): Promise<Assignment[]> =>
  (await authedHttp(`${P}/assignments`, listOf(assignmentSchema), { signal })).items;
export const createAssignment = (b: AssignmentInput): Promise<Assignment> => authedHttp(`${P}/assignments`, assignmentSchema, { method: "POST", body: b });
export const setAssignmentStatus = (id: string, status: Assignment["status"]): Promise<Assignment> =>
  authedHttp(`${P}/assignments/${id}/status`, assignmentSchema, { method: "PATCH", body: { status } });
export const deleteAssignment = (id: string): Promise<void> => authedHttp(`${P}/assignments/${id}`, null, { method: "DELETE" });

export const listExams = async (signal?: AbortSignal): Promise<Exam[]> => (await authedHttp(`${P}/exams`, listOf(examSchema), { signal })).items;
export const createExam = (b: ExamInput): Promise<Exam> => authedHttp(`${P}/exams`, examSchema, { method: "POST", body: b });
export const deleteExam = (id: string): Promise<void> => authedHttp(`${P}/exams/${id}`, null, { method: "DELETE" });

export const markAttendance = (b: AttendanceInput): Promise<AttendanceRecord> =>
  authedHttp(`${P}/attendance`, attendanceRecordSchema, { method: "PUT", body: b });
export const attendanceSummary = async (signal?: AbortSignal): Promise<AttendanceSummary[]> =>
  (await authedHttp(`${P}/attendance/summary`, listOf(attendanceSummarySchema), { signal })).items;
