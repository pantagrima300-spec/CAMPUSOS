import {
  adaptiveResultSchema,
  adaptiveSessionSchema,
  topicEstimatesSchema,
  evaluationSchema,
  collectionListSchema,
  facetsSchema,
  progressSchema,
  hintSchema,
  questionCollectionsSchema,
  questionListSchema,
  questionSchema,
  resultSchema,
  revealSchema,
  sessionListSchema,
  sessionViewSchema,
  type AnswerInput,
  type CollectionInput,
  type Facets,
  type Question,
  type QuestionInput,
  type SessionInput,
  type SessionView,
  type Result,
} from "@campusos/api-contracts";
import { z } from "zod";
import { authedHttp } from "../../lib/session";

const P = "/practice";
export const keys = {
  all: ["practice"] as const,
  facets: ["practice", "facets"] as const,
  questions: (qs: string) => ["practice", "questions", qs] as const,
  sessions: ["practice", "sessions"] as const,
  evaluation: ["practice", "evaluation"] as const,
  topicEstimates: ["practice", "topic-estimates"] as const,
  adaptive: (subject: string) => ["practice", "adaptive", subject] as const,
  progress: (subject: string) => ["practice", "progress", subject] as const,
  collections: ["practice", "collections"] as const,
  questionCollections: (id: string) => ["practice", "question-collections", id] as const,
  session: (id: string) => ["practice", "session", id] as const,
};

export interface BankFilters {
  subject_id?: string;
  kind?: string;
  source_kind?: string;
  q?: string;
  bookmarked?: boolean;
  collection_id?: string;
}

export function filterQuery(f: BankFilters): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) if (v !== undefined && v !== "" && v !== false) p.set(k, String(v));
  const s = p.toString();
  return s ? `?${s}&limit=100` : "?limit=100";
}

export const getFacets = (signal?: AbortSignal): Promise<Facets> => authedHttp(`${P}/facets`, facetsSchema, { signal });
export const listQuestions = (f: BankFilters, signal?: AbortSignal) => authedHttp(`${P}/questions${filterQuery(f)}`, questionListSchema, { signal });
export const createQuestion = (body: QuestionInput): Promise<Question> => authedHttp(`${P}/questions`, questionSchema, { method: "POST", body });
export const updateQuestion = (id: string, body: QuestionInput): Promise<Question> => authedHttp(`${P}/questions/${id}`, questionSchema, { method: "PUT", body });
export const deleteQuestion = (id: string): Promise<void> => authedHttp(`${P}/questions/${id}`, null, { method: "DELETE" });
export const setBookmark = (id: string, on: boolean): Promise<void> => authedHttp(`${P}/questions/${id}/bookmark`, null, { method: on ? "PUT" : "DELETE" });

export const listSessions = (signal?: AbortSignal) => authedHttp(`${P}/sessions`, sessionListSchema, { signal });
export const createSession = (body: SessionInput): Promise<SessionView> => authedHttp(`${P}/sessions`, sessionViewSchema, { method: "POST", body });
export const getSession = (id: string, signal?: AbortSignal): Promise<SessionView> => authedHttp(`${P}/sessions/${id}`, sessionViewSchema, { signal });
export const deleteSession = (id: string): Promise<void> => authedHttp(`${P}/sessions/${id}`, null, { method: "DELETE" });
export const answer = (id: string, body: AnswerInput): Promise<Result> => authedHttp(`${P}/sessions/${id}/answers`, resultSchema, { method: "POST", body });
export const reveal = (id: string, qid: string): Promise<z.infer<typeof revealSchema>> => authedHttp(`${P}/sessions/${id}/questions/${qid}/reveal`, revealSchema, { method: "POST" });
export const completeSession = (id: string): Promise<SessionView> => authedHttp(`${P}/sessions/${id}/complete`, sessionViewSchema, { method: "POST" });

export const listCollections = (signal?: AbortSignal) => authedHttp(`${P}/collections`, collectionListSchema, { signal });
export const createCollection = (body: CollectionInput) => authedHttp(`${P}/collections`, collectionListSchema, { method: "POST", body });
export const updateCollection = (id: string, body: CollectionInput) => authedHttp(`${P}/collections/${id}`, collectionListSchema, { method: "PUT", body });
export const deleteCollection = (id: string): Promise<void> => authedHttp(`${P}/collections/${id}`, null, { method: "DELETE" });
export const setCollectionMember = (id: string, qid: string, on: boolean): Promise<void> =>
  authedHttp(`${P}/collections/${id}/questions/${qid}`, null, { method: on ? "PUT" : "DELETE" });
export const getQuestionCollections = (qid: string, signal?: AbortSignal) => authedHttp(`${P}/questions/${qid}/collections`, questionCollectionsSchema, { signal });
export const getHint = (sid: string, qid: string, n: number) => authedHttp(`${P}/sessions/${sid}/questions/${qid}/hints/${n}`, hintSchema);
export const getProgress = (subject: string, signal?: AbortSignal) => authedHttp(`${P}/progress${subject ? `?subject_id=${subject}` : ""}`, progressSchema, { signal });

export const getSuggestions = (subjectId: string, signal?: AbortSignal) =>
  authedHttp(`/adaptive/next?limit=5${subjectId ? `&subject_id=${subjectId}` : ""}`, adaptiveResultSchema, { signal });
export const startSuggested = (subjectId: string) =>
  authedHttp(`/adaptive/session`, adaptiveSessionSchema, { method: "POST", body: { limit: 5, ...(subjectId ? { subject_id: subjectId } : {}) } });
export const getTopicEstimates = (signal?: AbortSignal) => authedHttp("/adaptive/topics", topicEstimatesSchema, { signal });
export const getEvaluation = (signal?: AbortSignal) => authedHttp("/adaptive/evaluation", evaluationSchema, { signal });
