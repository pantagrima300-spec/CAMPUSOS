import {
  askResultSchema,
  assistantActionSchema,
  assistantStatusSchema,
  chunkListSchema,
  conversationDetailSchema,
  conversationListSchema,
  conversationSchema,
  documentListSchema,
  documentResultSchema,
  documentSchema,
  sourceListSchema,
  type AssistantAction,
  type AskInput,
  type AskResult,
  type AssistantStatus,
  type Conversation,
  type ConversationDetail,
  type DocumentResult,
  type ReprocessMethod,
  type StudyDocument,
} from "@campusos/api-contracts";
import { ApiRequestError } from "../../lib/http";
import { authedHttp, authedStream } from "../../lib/session";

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
export const reprocessDocument = (id: string, opts?: { method: ReprocessMethod; confirmExternal?: boolean }): Promise<DocumentResult> =>
  authedHttp(`${A}/documents/${id}/reprocess`, documentResultSchema, {
    method: "POST",
    ...(opts ? { body: { method: opts.method, confirm_external: opts.confirmExternal === true } } : {}),
  });
export const deleteDocument = (id: string): Promise<void> => authedHttp(`${A}/documents/${id}`, null, { method: "DELETE" });
export const documentChunks = (id: string, signal?: AbortSignal) => authedHttp(`${A}/documents/${id}/chunks?limit=100`, chunkListSchema, { signal });
export const searchDocuments = (query: string, documentIds: string[]) => authedHttp(`${A}/search`, sourceListSchema, { method: "POST", body: { query, document_ids: documentIds } });

export const listConversations = (signal?: AbortSignal) => authedHttp(`${A}/conversations`, conversationListSchema, { signal });
export const createConversation = (): Promise<Conversation> => authedHttp(`${A}/conversations`, conversationSchema, { method: "POST", body: {} });
export const getConversation = (id: string, signal?: AbortSignal): Promise<ConversationDetail> => authedHttp(`${A}/conversations/${id}`, conversationDetailSchema, { signal });
export const renameConversation = (id: string, title: string): Promise<void> => authedHttp(`${A}/conversations/${id}`, null, { method: "PATCH", body: { title } });
export const deleteConversation = (id: string): Promise<void> => authedHttp(`${A}/conversations/${id}`, null, { method: "DELETE" });
export const ask = (id: string, body: AskInput): Promise<AskResult> => authedHttp(`${A}/conversations/${id}/messages`, askResultSchema, { method: "POST", body });

/**
 * Asks and receives the answer as it is written. onDelta gets raw draft text; the returned result is the
 * checked final message (citations verified against the sources), which replaces the draft. Aborting
 * `signal` stops the model call and nothing is saved. Rejects with ApiRequestError on any failure.
 */
export async function askStream(id: string, body: AskInput, signal: AbortSignal, onDelta: (text: string) => void): Promise<AskResult> {
  let result: AskResult | null = null;
  let failure: ApiRequestError | null = null;
  await authedStream(`${A}/conversations/${id}/messages/stream`, body, signal, (e) => {
    const d = e.data as { text?: unknown; code?: unknown; message?: unknown };
    if (e.event === "delta" && typeof d.text === "string") onDelta(d.text);
    else if (e.event === "done") {
      const parsed = askResultSchema.safeParse(e.data);
      if (!parsed.success) failure = new ApiRequestError("Unexpected response from the API.", 200, "bad_response");
      else result = parsed.data;
    } else if (e.event === "error") {
      failure = new ApiRequestError(typeof d.message === "string" ? d.message : "The assistant could not answer. Please try again.", 502, typeof d.code === "string" ? d.code : "ai_error");
    }
  });
  if (failure) throw failure;
  if (!result) throw new ApiRequestError("The answer was cut off before it finished. Nothing was saved; try again.", 0, "network_error");
  return result;
}

export const confirmAction = (id: string): Promise<AssistantAction> => authedHttp(`${A}/actions/${id}/confirm`, assistantActionSchema, { method: "POST", body: {} });
export const cancelAction = (id: string): Promise<AssistantAction> => authedHttp(`${A}/actions/${id}/cancel`, assistantActionSchema, { method: "POST", body: {} });
