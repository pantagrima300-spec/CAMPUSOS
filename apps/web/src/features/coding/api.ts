import {
  codingStatusSchema,
  problemListSchema,
  problemSchema,
  submissionListSchema,
  submissionSchema,
  type CodingStatus,
  type Problem,
  type ProblemInput,
  type RunInput,
  type Submission,
  type SubmitInput,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const C = "/coding";
export const keys = {
  all: ["coding"] as const,
  status: ["coding", "status"] as const,
  problems: ["coding", "problems"] as const,
  problem: (id: string) => ["coding", "problem", id] as const,
  history: (problemId?: string) => ["coding", "history", problemId ?? "all"] as const,
  submission: (id: string) => ["coding", "submission", id] as const,
};

export const getStatus = (signal?: AbortSignal): Promise<CodingStatus> => authedHttp(`${C}/status`, codingStatusSchema, { signal });
export const listProblems = (signal?: AbortSignal) => authedHttp(`${C}/problems`, problemListSchema, { signal });
export const getProblem = (id: string, signal?: AbortSignal): Promise<Problem> => authedHttp(`${C}/problems/${id}`, problemSchema, { signal });
export const createProblem = (body: ProblemInput): Promise<Problem> => authedHttp(`${C}/problems`, problemSchema, { method: "POST", body });
export const updateProblem = (id: string, body: ProblemInput): Promise<Problem> => authedHttp(`${C}/problems/${id}`, problemSchema, { method: "PUT", body });
export const deleteProblem = (id: string): Promise<void> => authedHttp(`${C}/problems/${id}`, null, { method: "DELETE" });

export const submit = (problemId: string, body: SubmitInput): Promise<Submission> => authedHttp(`${C}/problems/${problemId}/submissions`, submissionSchema, { method: "POST", body });
export const run = (body: RunInput): Promise<Submission> => authedHttp(`${C}/runs`, submissionSchema, { method: "POST", body });
export const getSubmission = (id: string, signal?: AbortSignal): Promise<Submission> => authedHttp(`${C}/submissions/${id}`, submissionSchema, { signal });
export const listSubmissions = (problemId?: string, signal?: AbortSignal) =>
  authedHttp(`${C}/submissions${problemId ? `?problem_id=${problemId}&limit=50` : "?limit=50"}`, submissionListSchema, { signal });
export const deleteSubmission = (id: string): Promise<void> => authedHttp(`${C}/submissions/${id}`, null, { method: "DELETE" });
