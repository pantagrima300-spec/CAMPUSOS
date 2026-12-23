import {
  codingStatusSchema,
  problemListSchema,
  problemSchema,
  submissionListSchema,
  submissionSchema,
  type ProblemInput,
  type RunInput,
  type SubmitInput,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const C = "/coding";
export const getStatus = (signal?: AbortSignal) => authedHttp(`${C}/status`, codingStatusSchema, { signal });
export const listProblems = (signal?: AbortSignal) => authedHttp(`${C}/problems`, problemListSchema, { signal });
export const getProblem = (id: string, signal?: AbortSignal) => authedHttp(`${C}/problems/${id}`, problemSchema, { signal });
export const createProblem = (body: ProblemInput) => authedHttp(`${C}/problems`, problemSchema, { method: "POST", body });
export const deleteProblem = (id: string) => authedHttp(`${C}/problems/${id}`, null, { method: "DELETE" });
export const submit = (problemId: string, body: SubmitInput) => authedHttp(`${C}/problems/${problemId}/submissions`, submissionSchema, { method: "POST", body });
export const run = (body: RunInput) => authedHttp(`${C}/runs`, submissionSchema, { method: "POST", body });
export const getSubmission = (id: string, signal?: AbortSignal) => authedHttp(`${C}/submissions/${id}`, submissionSchema, { signal });
export const listSubmissions = (signal?: AbortSignal) => authedHttp(`${C}/submissions?limit=50`, submissionListSchema, { signal });
export const deleteSubmission = (id: string) => authedHttp(`${C}/submissions/${id}`, null, { method: "DELETE" });
