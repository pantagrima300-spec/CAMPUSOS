import { docDetailSchema, docItemSchema, docListSchema, type DocItemPatch } from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const D = "/docintel";
export const listDocs = (signal?: AbortSignal) => authedHttp(`${D}/documents`, docListSchema, { signal });
export const getDoc = (id: string, signal?: AbortSignal) => authedHttp(`${D}/documents/${id}`, docDetailSchema, { signal });
export const analyseDoc = (id: string) => authedHttp(`${D}/documents/${id}/analyse`, docDetailSchema, { method: "POST" });
export const setDocType = (id: string, doc_type: string) => authedHttp(`${D}/documents/${id}/type`, docDetailSchema, { method: "PUT", body: { doc_type } });
export const markReviewed = (id: string) => authedHttp(`${D}/documents/${id}/review`, docDetailSchema, { method: "POST" });
export const patchItem = (id: string, body: DocItemPatch) => authedHttp(`${D}/items/${id}`, docItemSchema, { method: "PATCH", body });
