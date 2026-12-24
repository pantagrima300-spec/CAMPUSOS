import {
  askResultSchema,
  assistantStatusSchema,
  chunkListSchema,
  conversationDetailSchema,
  conversationListSchema,
  conversationSchema,
  documentListSchema,
  documentResultSchema,
  sourceListSchema,
  type AskInput,
  type ReprocessMethod,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const A = "/assistant";

export const getStatus = (signal?: AbortSignal) => authedHttp(`${A}/status`, assistantStatusSchema, { signal });
export const setConsent = (on: boolean) => authedHttp(`${A}/consent`, null, { method: on ? "PUT" : "DELETE" });

export const listDocuments = (signal?: AbortSignal) => authedHttp(`${A}/documents`, documentListSchema, { signal });
export interface PickedFile {
  uri: string;
  name: string;
  mimeType?: string | undefined;
}
export function uploadDocument(file: PickedFile, title: string) {
  const form = new FormData();
  // React Native reads the file from its uri when it sends the request.
  form.append("file", { uri: file.uri, name: file.name, type: file.mimeType ?? "application/octet-stream" } as unknown as Blob);
  if (title.trim()) form.append("title", title.trim());
  return authedHttp(`${A}/documents`, documentResultSchema, { method: "POST", body: form });
}
export const reprocessDocument = (id: string, opts?: { method: ReprocessMethod; confirmExternal?: boolean }) =>
  authedHttp(`${A}/documents/${id}/reprocess`, documentResultSchema, {
    method: "POST",
    ...(opts ? { body: { method: opts.method, confirm_external: opts.confirmExternal === true } } : {}),
  });
export const deleteDocument = (id: string) => authedHttp(`${A}/documents/${id}`, null, { method: "DELETE" });
export const documentChunks = (id: string, signal?: AbortSignal) => authedHttp(`${A}/documents/${id}/chunks?limit=100`, chunkListSchema, { signal });
export const searchDocuments = (query: string, documentIds: string[]) => authedHttp(`${A}/search`, sourceListSchema, { method: "POST", body: { query, document_ids: documentIds } });

export const listConversations = (signal?: AbortSignal) => authedHttp(`${A}/conversations`, conversationListSchema, { signal });
export const createConversation = () => authedHttp(`${A}/conversations`, conversationSchema, { method: "POST", body: {} });
export const getConversation = (id: string, signal?: AbortSignal) => authedHttp(`${A}/conversations/${id}`, conversationDetailSchema, { signal });
export const deleteConversation = (id: string) => authedHttp(`${A}/conversations/${id}`, null, { method: "DELETE" });
export const ask = (id: string, body: AskInput) => authedHttp(`${A}/conversations/${id}/messages`, askResultSchema, { method: "POST", body });
