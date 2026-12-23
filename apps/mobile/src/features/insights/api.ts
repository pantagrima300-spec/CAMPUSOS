import { explanationSchema, insightsReportSchema, insightsStatusSchema, pathSchema } from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const I = "/insights";
export const getOverview = (signal?: AbortSignal) => authedHttp(`${I}/overview`, insightsReportSchema, { signal });
export const getPath = (subjectId: string, signal?: AbortSignal) => authedHttp(`${I}/path?subject_id=${subjectId}`, pathSchema, { signal });
export const getStatus = (signal?: AbortSignal) => authedHttp(`${I}/status`, insightsStatusSchema, { signal });
export const explain = () => authedHttp(`${I}/explain`, explanationSchema, { method: "POST" });
