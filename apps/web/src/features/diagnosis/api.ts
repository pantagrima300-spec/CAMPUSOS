import {
  attemptDiagnosisSchema,
  codeDiagnosisResponseSchema,
  codePatternReportSchema,
  codeRecentSchema,
  followupReportSchema,
  patternReportSchema,
  recentDiagnosesSchema,
  type DiagnosisFeedbackInput,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

export const keys = {
  recent: ["diagnosis", "recent"] as const,
  patterns: ["diagnosis", "patterns"] as const,
  followup: ["diagnosis", "followup"] as const,
  attempt: (id: string) => ["diagnosis", "attempt", id] as const,
  codeRecent: ["diagnosis", "code", "recent"] as const,
  codePatterns: ["diagnosis", "code", "patterns"] as const,
  code: (id: string) => ["diagnosis", "code", id] as const,
};

export const listRecent = () => authedHttp("/diagnosis/recent", recentDiagnosesSchema);
export const getPatterns = () => authedHttp("/diagnosis/patterns", patternReportSchema);
export const getFollowup = () => authedHttp("/diagnosis/followup", followupReportSchema);
export const getAttempt = (id: string) => authedHttp(`/diagnosis/attempts/${id}`, attemptDiagnosisSchema);
export const sendFeedback = (id: string, input: DiagnosisFeedbackInput) =>
  authedHttp(`/diagnosis/attempts/${id}/feedback`, null, { method: "PUT", body: input });

export const listCodeRecent = () => authedHttp("/diagnosis/coding/recent", codeRecentSchema);
export const getCodePatterns = () => authedHttp("/diagnosis/coding/patterns", codePatternReportSchema);
export const getCode = (id: string, hint?: number) =>
  authedHttp(`/diagnosis/coding/${id}${hint ? `?hint=${hint}` : ""}`, codeDiagnosisResponseSchema);
export const sendCodeFeedback = (id: string, input: DiagnosisFeedbackInput) =>
  authedHttp(`/diagnosis/coding/${id}/feedback`, null, { method: "PUT", body: input });
