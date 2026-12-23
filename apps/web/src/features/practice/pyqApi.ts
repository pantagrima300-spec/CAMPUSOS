import {
  pyqAnalysisSchema,
  pyqPaperDetailSchema,
  pyqPaperListSchema,
  pyqPromotedSchema,
  pyqQuestionSchema,
  pyqSimilarSchema,
  type PyqEdit,
  type PyqPaperInput,
  type PyqPromoteInput,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const Y = "/pyq";
export const pyqKeys = {
  all: ["pyq"] as const,
  papers: (subject: string) => ["pyq", "papers", subject] as const,
  paper: (id: string) => ["pyq", "paper", id] as const,
  analysis: (subject: string) => ["pyq", "analysis", subject] as const,
  similar: (id: string) => ["pyq", "similar", id] as const,
};

export const listPapers = (subject: string, signal?: AbortSignal) => authedHttp(`${Y}/papers?subject_id=${subject}`, pyqPaperListSchema, { signal });
export const createPaper = (body: PyqPaperInput) => authedHttp(`${Y}/papers`, pyqPaperDetailSchema, { method: "POST", body });
export const getPaper = (id: string, signal?: AbortSignal) => authedHttp(`${Y}/papers/${id}`, pyqPaperDetailSchema, { signal });
export const deletePaper = (id: string): Promise<void> => authedHttp(`${Y}/papers/${id}`, null, { method: "DELETE" });
export const remapPaper = (id: string) => authedHttp(`${Y}/papers/${id}/remap`, pyqPaperDetailSchema, { method: "POST" });
export const reviewPaper = (id: string, action: "confirm" | "discard") => authedHttp(`${Y}/papers/${id}/review`, pyqPaperDetailSchema, { method: "POST", body: { action } });
export const editQuestion = (id: string, body: PyqEdit) => authedHttp(`${Y}/questions/${id}`, pyqQuestionSchema, { method: "PUT", body });
export const deleteQuestion = (id: string): Promise<void> => authedHttp(`${Y}/questions/${id}`, null, { method: "DELETE" });
export const getSimilar = (id: string, signal?: AbortSignal) => authedHttp(`${Y}/questions/${id}/similar`, pyqSimilarSchema, { signal });
export const promoteQuestion = (id: string, body: PyqPromoteInput) => authedHttp(`${Y}/questions/${id}/promote`, pyqPromotedSchema, { method: "POST", body });
export const getAnalysis = (subject: string, signal?: AbortSignal) => authedHttp(`${Y}/analysis?subject_id=${subject}`, pyqAnalysisSchema, { signal });
