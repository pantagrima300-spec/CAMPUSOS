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

const P = "/diagnosis";
export const listRecent = (signal?: AbortSignal) => authedHttp(`${P}/recent`, recentDiagnosesSchema, { signal });
export const getPatterns = (signal?: AbortSignal) => authedHttp(`${P}/patterns`, patternReportSchema, { signal });
export const getFollowup = (signal?: AbortSignal) => authedHttp(`${P}/followup`, followupReportSchema, { signal });
export const getAttempt = (id: string, signal?: AbortSignal) => authedHttp(`${P}/attempts/${id}`, attemptDiagnosisSchema, { signal });
export const sendFeedback = (id: string, body: DiagnosisFeedbackInput) => authedHttp(`${P}/attempts/${id}/feedback`, null, { method: "PUT", body });

export const listCodeRecent = (signal?: AbortSignal) => authedHttp(`${P}/coding/recent`, codeRecentSchema, { signal });
export const getCodePatterns = (signal?: AbortSignal) => authedHttp(`${P}/coding/patterns`, codePatternReportSchema, { signal });
export const getCode = (id: string, hint?: number) => authedHttp(`${P}/coding/${id}${hint ? `?hint=${hint}` : ""}`, codeDiagnosisResponseSchema);
export const sendCodeFeedback = (id: string, body: DiagnosisFeedbackInput) => authedHttp(`${P}/coding/${id}/feedback`, null, { method: "PUT", body });
