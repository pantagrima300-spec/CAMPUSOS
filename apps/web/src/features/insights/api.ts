import { explanationSchema, insightsReportSchema, insightsStatusSchema, pathSchema, type Explanation, type InsightsReport, type InsightsStatus, type LearningPath } from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const I = "/insights";
export const keys = {
  all: ["insights"] as const,
  overview: ["insights", "overview"] as const,
  status: ["insights", "status"] as const,
  path: (subjectId: string) => ["insights", "path", subjectId] as const,
};

export const getOverview = (signal?: AbortSignal): Promise<InsightsReport> => authedHttp(`${I}/overview`, insightsReportSchema, { signal });
export const getPath = (subjectId: string, signal?: AbortSignal): Promise<LearningPath> => authedHttp(`${I}/path?subject_id=${subjectId}`, pathSchema, { signal });
export const getStatus = (signal?: AbortSignal): Promise<InsightsStatus> => authedHttp(`${I}/status`, insightsStatusSchema, { signal });
export const explain = (): Promise<Explanation> => authedHttp(`${I}/explain`, explanationSchema, { method: "POST" });
