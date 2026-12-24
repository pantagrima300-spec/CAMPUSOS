import { goalListSchema, goalViewSchema, learningProfileSchema, learningSharingSchema, revisionReportSchema, type GoalInput, type ShareableMetric } from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

export const keys = {
  profile: ["learning", "profile"] as const,
  revision: ["learning", "revision"] as const,
  sharing: ["learning", "sharing"] as const,
  goals: ["learning", "goals"] as const,
};

export const getProfile = () => authedHttp("/learning/profile", learningProfileSchema);
export const getRevision = () => authedHttp("/learning/revision-suggestions", revisionReportSchema);
export const getSharing = () => authedHttp("/learning/sharing", learningSharingSchema);
export const setSharing = (roomId: string, metrics: ShareableMetric[]) =>
  authedHttp(`/learning/sharing/${roomId}`, null, { method: "PUT", body: { metrics } });

export const listGoals = () => authedHttp("/learning/goals", goalListSchema);
export const createGoal = (input: GoalInput) => authedHttp("/learning/goals", goalViewSchema, { method: "POST", body: input });
export const deleteGoal = (id: string) => authedHttp(`/learning/goals/${id}`, null, { method: "DELETE" });
