import {
  importResultSchema,
  listOf,
  nowLocal,
  planViewSchema,
  settingsResponseSchema,
  studySessionSchema,
  topicListSchema,
  topicSchema,
  type PlanView,
  type Settings,
  type StudySession,
  type Topic,
  type TopicInput,
  type TopicUpdate,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const P = "/planner";
export const keys = { topics: ["planner", "topics"] as const, settings: ["planner", "settings"] as const, plan: (week: string) => ["planner", "plan", week] as const };

export const listTopics = (signal?: AbortSignal) => authedHttp(`${P}/topics`, topicListSchema, { signal });
export const createTopic = (b: TopicInput): Promise<Topic> => authedHttp(`${P}/topics`, topicSchema, { method: "POST", body: b });
export const updateTopic = (id: string, b: TopicUpdate): Promise<Topic> => authedHttp(`${P}/topics/${id}`, topicSchema, { method: "PUT", body: b });
export const setTopicStatus = (id: string, status: Topic["status"]): Promise<Topic> => authedHttp(`${P}/topics/${id}/status`, topicSchema, { method: "PATCH", body: { status } });
export const deleteTopic = (id: string): Promise<void> => authedHttp(`${P}/topics/${id}`, null, { method: "DELETE" });
export const importTopics = (subjectId: string, text: string) => authedHttp(`${P}/subjects/${subjectId}/import`, importResultSchema, { method: "POST", body: { text } });

export const getSettings = (signal?: AbortSignal): Promise<Settings> => authedHttp(`${P}/settings`, settingsResponseSchema, { signal });
export const putSettings = (b: Settings): Promise<Settings> => authedHttp(`${P}/settings`, settingsResponseSchema, { method: "PUT", body: b });

export const getPlan = (week: string, signal?: AbortSignal): Promise<PlanView> =>
  authedHttp(`${P}/plan?week_start=${week}&now_local=${encodeURIComponent(nowLocal())}`, planViewSchema, { signal });
export const generatePlan = (week: string): Promise<PlanView> => authedHttp(`${P}/plan/generate`, planViewSchema, { method: "POST", body: { week_start: week, now_local: nowLocal() } });
export const setSessionStatus = (id: string, status: StudySession["status"]): Promise<StudySession> =>
  authedHttp(`${P}/sessions/${id}/status`, studySessionSchema, { method: "PATCH", body: { status, now_local: nowLocal() } });

export { listOf };
