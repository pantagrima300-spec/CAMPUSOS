import {
  bulkResultSchema, gapReportSchema, knowledgeRecsSchema, nodeLinksSchema, suggestionListSchema, graphImportResultSchema, knowledgeEdgeSchema, knowledgeGraphSchema, knowledgeNodeSchema, prereqListSchema,
  type EdgeInput, type GapReport, type KnowledgeRecs, type NodeLinks, type SuggestionList, type KnowledgeEdge, type KnowledgeGraph, type KnowledgeNode, type NodeInput, type Prereq,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const K = "/knowledge";
export const keys = {
  all: ["knowledge"] as const,
  graph: (subjectId: string) => ["knowledge", "graph", subjectId] as const,
  gaps: (subjectId: string) => ["knowledge", "gaps", subjectId] as const,
  recs: (subjectId: string) => ["knowledge", "recs", subjectId] as const,
  links: (nodeId: string) => ["knowledge", "links", nodeId] as const,
  suggestions: (nodeId: string) => ["knowledge", "suggestions", nodeId] as const,
  prereqs: (nodeId: string) => ["knowledge", "prereqs", nodeId] as const,
};

export const getGraph = (subjectId: string, signal?: AbortSignal): Promise<KnowledgeGraph> => authedHttp(`${K}/graph?subject_id=${subjectId}`, knowledgeGraphSchema, { signal });
export const getGaps = (subjectId: string, signal?: AbortSignal): Promise<GapReport> => authedHttp(`${K}/gaps?subject_id=${subjectId}`, gapReportSchema, { signal });
export const getPrereqs = (nodeId: string, signal?: AbortSignal): Promise<Prereq[]> => authedHttp(`${K}/nodes/${nodeId}/prerequisites`, prereqListSchema, { signal }).then((r) => r.items);
export const importText = (subject_id: string, text: string) => authedHttp(`${K}/import`, graphImportResultSchema, { method: "POST", body: { subject_id, text } });
export const bulk = (subject_id: string, action: "confirm_suggested" | "discard_suggested") => authedHttp(`${K}/bulk`, bulkResultSchema, { method: "POST", body: { subject_id, action } });
export const createNode = (body: NodeInput): Promise<KnowledgeNode> => authedHttp(`${K}/nodes`, knowledgeNodeSchema, { method: "POST", body });
export const setNodeStatus = (id: string, status: "confirmed" | "rejected"): Promise<KnowledgeNode> => authedHttp(`${K}/nodes/${id}/status`, knowledgeNodeSchema, { method: "PUT", body: { status } });
export const deleteNode = (id: string): Promise<void> => authedHttp(`${K}/nodes/${id}`, null, { method: "DELETE" });
export const createEdge = (body: EdgeInput): Promise<KnowledgeEdge> => authedHttp(`${K}/edges`, knowledgeEdgeSchema, { method: "POST", body });
export const setEdgeStatus = (id: string, status: "confirmed" | "rejected"): Promise<KnowledgeEdge> => authedHttp(`${K}/edges/${id}/status`, knowledgeEdgeSchema, { method: "PUT", body: { status } });
export const deleteEdge = (id: string): Promise<void> => authedHttp(`${K}/edges/${id}`, null, { method: "DELETE" });
export const getRecs = (subjectId: string, signal?: AbortSignal): Promise<KnowledgeRecs> => authedHttp(`${K}/recommendations?subject_id=${subjectId}`, knowledgeRecsSchema, { signal });
export const getLinks = (nodeId: string, signal?: AbortSignal): Promise<NodeLinks> => authedHttp(`${K}/nodes/${nodeId}/links`, nodeLinksSchema, { signal });
export const getSuggestions = (nodeId: string, signal?: AbortSignal): Promise<SuggestionList> => authedHttp(`${K}/nodes/${nodeId}/suggestions`, suggestionListSchema, { signal });
export const addLink = (nodeId: string, target: { document_id: string } | { question_id: string }): Promise<NodeLinks> => authedHttp(`${K}/nodes/${nodeId}/links`, nodeLinksSchema, { method: "POST", body: target });
export const deleteLink = (id: string): Promise<void> => authedHttp(`${K}/links/${id}`, null, { method: "DELETE" });
