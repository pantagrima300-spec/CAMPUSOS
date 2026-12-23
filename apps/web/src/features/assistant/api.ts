import {
  askResultSchema,
  assistantStatusSchema,
  chunkListSchema,
  conversationDetailSchema,
  conversationListSchema,
  conversationSchema,
  documentListSchema,
  documentResultSchema,
  documentSchema,
  sourceListSchema,
  type AskInput,
  type AskResult,
  type AssistantStatus,
  type Conversation,
  type ConversationDetail,
  type DocumentResult,
  type StudyDocument,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const A = "/assistant";
export const keys = {
  status: ["assistant", "status"] as const,
  documents: ["assistant", "documents"] as const,
  chunks: (id: string) => ["assistant", "chunks", id] as const,
  conversations: ["assistant", "conversations"] as const,
  conversation: (id: string) => ["assistant", "conversation", id] as const,
};

export const getStatus = (signal?: AbortSignal): Promise<AssistantStatus> => authedHttp(`${A}/status`, assistantStatusSchema, { signal });
export const setConsent = (on: boolean): Promise<void> => authedHttp(`${A}/consent`, null, { method: on ? "PUT" : "DELETE" });

export const listDocuments = (signal?: AbortSignal) => authedHttp(`${A}/documents`, documentListSchema, { signal });
export function uploadDocument(file: File, title: string): Promise<DocumentResult> {
  const form = new FormData();
  form.append("file", file);
  if (title.trim()) form.append("title", title.trim());
  return authedHttp(`${A}/documents`, documentResultSchema, { method: "POST", body: form });
}
export const renameDocument = (id: string, title: string): Promise<StudyDocument> => authedHttp(`${A}/documents/${id}`, documentSchema, { method: "PATCH", body: { title, subject_id: null } });
export const reprocessDocument = (id: string): Promise<DocumentResult> => authedHttp(`${A}/documents/${id}/reprocess`, documentResultSchema, { method: "POST" });
export const deleteDocument = (id: string): Promise<void> => authedHttp(`${A}/documents/${id}`, null, { method: "DELETE" });
export const documentChunks = (id: string, signal?: AbortSignal) => authedHttp(`${A}/documents/${id}/chunks?limit=100`, chunkListSchema, { signal });
export const searchDocuments = (query: string, documentIds: string[]) => authedHttp(`${A}/search`, sourceListSchema, { method: "POST", body: { query, document_ids: documentIds } });

export const listConversations = (signal?: AbortSignal) => authedHttp(`${A}/conversations`, conversationListSchema, { signal });
export const createConversation = (): Promise<Conversation> => authedHttp(`${A}/conversations`, conversationSchema, { method: "POST", body: {} });
export const getConversation = (id: string, signal?: AbortSignal): Promise<ConversationDetail> => authedHttp(`${A}/conversations/${id}`, conversationDetailSchema, { signal });
export const deleteConversation = (id: string): Promise<void> => authedHttp(`${A}/conversations/${id}`, null, { method: "DELETE" });
export const ask = (id: string, body: AskInput): Promise<AskResult> => authedHttp(`${A}/conversations/${id}/messages`, askResultSchema, { method: "POST", body });
