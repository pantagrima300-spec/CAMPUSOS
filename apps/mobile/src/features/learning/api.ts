import { goalListSchema, goalViewSchema, learningProfileSchema, learningSharingSchema, revisionReportSchema, type GoalInput, type ShareableMetric } from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

export const getProfile = (signal?: AbortSignal) => authedHttp("/learning/profile", learningProfileSchema, { signal });
export const getRevision = (signal?: AbortSignal) => authedHttp("/learning/revision-suggestions", revisionReportSchema, { signal });
export const getSharing = (signal?: AbortSignal) => authedHttp("/learning/sharing", learningSharingSchema, { signal });
export const setSharing = (roomId: string, metrics: ShareableMetric[]) =>
  authedHttp(`/learning/sharing/${roomId}`, null, { method: "PUT", body: { metrics } });

export const listGoals = (signal?: AbortSignal) => authedHttp("/learning/goals", goalListSchema, { signal });
export const createGoal = (input: GoalInput) => authedHttp("/learning/goals", goalViewSchema, { method: "POST", body: input });
export const deleteGoal = (id: string) => authedHttp(`/learning/goals/${id}`, null, { method: "DELETE" });
