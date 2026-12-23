import {
  adaptiveResultSchema,
  adaptiveSessionSchema,
  evaluationSchema,
  topicEstimatesSchema,
  collectionListSchema,
  progressSchema,
  questionCollectionsSchema,
  facetsSchema,
  questionListSchema,
  questionSchema,
  resultSchema,
  hintSchema,
  revealSchema,
  sessionListSchema,
  sessionViewSchema,
  type AnswerInput,
  type CollectionInput,
  type QuestionInput,
  type SessionInput,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const P = "/practice";

export const getFacets = (signal?: AbortSignal) => authedHttp(`${P}/facets`, facetsSchema, { signal });
export const listQuestions = (signal?: AbortSignal) => authedHttp(`${P}/questions?limit=100`, questionListSchema, { signal });
export const createQuestion = (body: QuestionInput) => authedHttp(`${P}/questions`, questionSchema, { method: "POST", body });
export const deleteQuestion = (id: string) => authedHttp(`${P}/questions/${id}`, null, { method: "DELETE" });
export const setBookmark = (id: string, on: boolean) => authedHttp(`${P}/questions/${id}/bookmark`, null, { method: on ? "PUT" : "DELETE" });

export const listSessions = (signal?: AbortSignal) => authedHttp(`${P}/sessions`, sessionListSchema, { signal });
export const createSession = (body: SessionInput) => authedHttp(`${P}/sessions`, sessionViewSchema, { method: "POST", body });
export const getSession = (id: string, signal?: AbortSignal) => authedHttp(`${P}/sessions/${id}`, sessionViewSchema, { signal });
export const answer = (id: string, body: AnswerInput) => authedHttp(`${P}/sessions/${id}/answers`, resultSchema, { method: "POST", body });
export const reveal = (id: string, qid: string) => authedHttp(`${P}/sessions/${id}/questions/${qid}/reveal`, revealSchema, { method: "POST" });
export const getHint = (id: string, qid: string, n: number) => authedHttp(`${P}/sessions/${id}/questions/${qid}/hints/${n}`, hintSchema);
export const completeSession = (id: string) => authedHttp(`${P}/sessions/${id}/complete`, sessionViewSchema, { method: "POST" });

export const getProgress = (subject: string, signal?: AbortSignal) => authedHttp(`${P}/progress${subject ? `?subject_id=${subject}` : ""}`, progressSchema, { signal });
export const listCollections = (signal?: AbortSignal) => authedHttp(`${P}/collections`, collectionListSchema, { signal });
export const createCollection = (body: CollectionInput) => authedHttp(`${P}/collections`, collectionListSchema, { method: "POST", body });
export const updateCollection = (id: string, body: CollectionInput) => authedHttp(`${P}/collections/${id}`, collectionListSchema, { method: "PUT", body });
export const deleteCollection = (id: string) => authedHttp(`${P}/collections/${id}`, null, { method: "DELETE" });
export const setCollectionMember = (id: string, qid: string, on: boolean) => authedHttp(`${P}/collections/${id}/questions/${qid}`, null, { method: on ? "PUT" : "DELETE" });
export const getQuestionCollections = (qid: string, signal?: AbortSignal) => authedHttp(`${P}/questions/${qid}/collections`, questionCollectionsSchema, { signal });

export const getSuggestions = (signal?: AbortSignal) => authedHttp("/adaptive/next?limit=5", adaptiveResultSchema, { signal });
export const startSuggested = () => authedHttp("/adaptive/session", adaptiveSessionSchema, { method: "POST", body: { limit: 5 } });
export const getTopicEstimates = (signal?: AbortSignal) => authedHttp("/adaptive/topics", topicEstimatesSchema, { signal });
export const getEvaluation = (signal?: AbortSignal) => authedHttp("/adaptive/evaluation", evaluationSchema, { signal });
