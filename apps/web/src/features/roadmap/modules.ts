export type ModuleStatus = "foundation" | "planned";

export interface ProductModule {
  name: string;
  summary: string;
  phase: number;
  status: ModuleStatus;
}

/**
 * Honest build status. Nothing here is marked available until its phase has
 * shipped with tests. Keep in sync with docs/implementation-status.md.
 */
export const MODULES: readonly ProductModule[] = [
  { name: "Identity & workspace", summary: "Register, choose your university, programme and semester.", phase: 1, status: "planned" },
  { name: "Academic Command Center", summary: "Subjects, timetable, assignments, exams and your own attendance tracking.", phase: 2, status: "planned" },
  { name: "Smart Study Planner", summary: "Turn your syllabus into topics and a realistic weekly plan.", phase: 3, status: "planned" },
  { name: "Group Study Rooms", summary: "Shared timers, tasks and chat with other students.", phase: 4, status: "planned" },
  { name: "AI Study Assistant", summary: "Ask questions about your own notes, with sources.", phase: 5, status: "planned" },
  { name: "PracticeLab", summary: "Practise from your own question bank: MCQ, numerical and short answer.", phase: 6, status: "planned" },
  { name: "Coding Arena", summary: "Write problems with tests and run solutions in an isolated sandbox (Python, JavaScript).", phase: 7, status: "planned" },
  { name: "Insights", summary: "Strengths, weaknesses, recommendations and learning paths from your own practice.", phase: 8, status: "planned" },
  { name: "Placement Preparation", summary: "DSA roadmap, projects and interview tracking.", phase: 9, status: "planned" },
  { name: "Opportunity Hub", summary: "Track internships, hackathons and scholarships with sources.", phase: 9, status: "planned" },
];
