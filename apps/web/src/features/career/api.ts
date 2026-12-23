import {
  careerOverviewSchema, dsaItemSchema, dsaListSchema, opportunityListSchema, opportunitySchema, projectListSchema, projectSchema,
  type CareerOverview, type DsaInput, type DsaItem, type Opportunity, type OpportunityInput, type Project, type ProjectInput,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const C = "/career";
export const keys = {
  all: ["career"] as const,
  overview: ["career", "overview"] as const,
  dsa: (q: string) => ["career", "dsa", q] as const,
  projects: ["career", "projects"] as const,
  opps: (q: string) => ["career", "opps", q] as const,
};

export const getOverview = (signal?: AbortSignal): Promise<CareerOverview> => authedHttp(`${C}/overview`, careerOverviewSchema, { signal });
export const setChecklist = (key: string, done: boolean): Promise<void> => authedHttp(`${C}/checklist/${key}`, null, { method: "PUT", body: { done } });

export const listDsa = (query: string, signal?: AbortSignal): Promise<DsaItem[]> => authedHttp(`${C}/dsa${query}`, dsaListSchema, { signal }).then((r) => r.items);
export const createDsa = (body: DsaInput): Promise<DsaItem> => authedHttp(`${C}/dsa`, dsaItemSchema, { method: "POST", body });
export const updateDsa = (id: string, body: DsaInput): Promise<DsaItem> => authedHttp(`${C}/dsa/${id}`, dsaItemSchema, { method: "PUT", body });
export const deleteDsa = (id: string): Promise<void> => authedHttp(`${C}/dsa/${id}`, null, { method: "DELETE" });

export const listProjects = (signal?: AbortSignal): Promise<Project[]> => authedHttp(`${C}/projects`, projectListSchema, { signal }).then((r) => r.items);
export const createProject = (body: ProjectInput): Promise<Project> => authedHttp(`${C}/projects`, projectSchema, { method: "POST", body });
export const updateProject = (id: string, body: ProjectInput): Promise<Project> => authedHttp(`${C}/projects/${id}`, projectSchema, { method: "PUT", body });
export const deleteProject = (id: string): Promise<void> => authedHttp(`${C}/projects/${id}`, null, { method: "DELETE" });

export const listOpps = (query: string, signal?: AbortSignal): Promise<Opportunity[]> => authedHttp(`${C}/opportunities${query}`, opportunityListSchema, { signal }).then((r) => r.items);
export const getOpp = (id: string, signal?: AbortSignal): Promise<Opportunity> => authedHttp(`${C}/opportunities/${id}`, opportunitySchema, { signal });
export const createOpp = (body: OpportunityInput): Promise<Opportunity> => authedHttp(`${C}/opportunities`, opportunitySchema, { method: "POST", body });
export const updateOpp = (id: string, body: Omit<OpportunityInput, "status">): Promise<Opportunity> => authedHttp(`${C}/opportunities/${id}`, opportunitySchema, { method: "PUT", body });
export const deleteOpp = (id: string): Promise<void> => authedHttp(`${C}/opportunities/${id}`, null, { method: "DELETE" });
export const setOppStatus = (id: string, status: string, note: string): Promise<Opportunity> => authedHttp(`${C}/opportunities/${id}/status`, opportunitySchema, { method: "PUT", body: { status, note } });
export const addEvent = (id: string, body: { kind: string; at: string; note: string }): Promise<Opportunity> => authedHttp(`${C}/opportunities/${id}/events`, opportunitySchema, { method: "POST", body });
export const deleteEvent = (id: string, eid: string): Promise<void> => authedHttp(`${C}/opportunities/${id}/events/${eid}`, null, { method: "DELETE" });
