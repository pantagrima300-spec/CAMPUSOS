import {
  knowledgeGraphSchema,
  pyqAnalysisSchema,
  pyqPaperDetailSchema,
  pyqPaperListSchema,
  pyqPromotedSchema,
  pyqQuestionSchema,
  type PyqEdit,
  type PyqPaperInput,
  type PyqPromoteInput,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const Y = "/pyq";
export const listPapers = (subject: string, signal?: AbortSignal) => authedHttp(`${Y}/papers?subject_id=${subject}`, pyqPaperListSchema, { signal });
export const createPaper = (body: PyqPaperInput) => authedHttp(`${Y}/papers`, pyqPaperDetailSchema, { method: "POST", body });
export const getPaper = (id: string, signal?: AbortSignal) => authedHttp(`${Y}/papers/${id}`, pyqPaperDetailSchema, { signal });
export const deletePaper = (id: string) => authedHttp(`${Y}/papers/${id}`, null, { method: "DELETE" });
export const remapPaper = (id: string) => authedHttp(`${Y}/papers/${id}/remap`, pyqPaperDetailSchema, { method: "POST" });
export const reviewPaper = (id: string, action: "confirm" | "discard") => authedHttp(`${Y}/papers/${id}/review`, pyqPaperDetailSchema, { method: "POST", body: { action } });
export const editQuestion = (id: string, body: PyqEdit) => authedHttp(`${Y}/questions/${id}`, pyqQuestionSchema, { method: "PUT", body });
export const deleteQuestion = (id: string) => authedHttp(`${Y}/questions/${id}`, null, { method: "DELETE" });
export const promoteQuestion = (id: string, body: PyqPromoteInput) => authedHttp(`${Y}/questions/${id}/promote`, pyqPromotedSchema, { method: "POST", body });
export const getAnalysis = (subject: string, signal?: AbortSignal) => authedHttp(`${Y}/analysis?subject_id=${subject}`, pyqAnalysisSchema, { signal });
export const getGraph = (subject: string, signal?: AbortSignal) => authedHttp(`/knowledge/graph?subject_id=${subject}`, knowledgeGraphSchema, { signal });
