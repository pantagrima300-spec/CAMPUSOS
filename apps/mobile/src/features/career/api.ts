import {
  careerOverviewSchema, dsaItemSchema, dsaListSchema, opportunityListSchema, opportunitySchema, projectListSchema, projectSchema,
  type DsaInput, type OpportunityInput, type ProjectInput,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const C = "/career";
export const getOverview = (signal?: AbortSignal) => authedHttp(`${C}/overview`, careerOverviewSchema, { signal });
export const setChecklist = (key: string, done: boolean) => authedHttp(`${C}/checklist/${key}`, null, { method: "PUT", body: { done } });

export const listDsa = (signal?: AbortSignal) => authedHttp(`${C}/dsa`, dsaListSchema, { signal }).then((r) => r.items);
export const createDsa = (body: DsaInput) => authedHttp(`${C}/dsa`, dsaItemSchema, { method: "POST", body });
export const updateDsa = (id: string, body: DsaInput) => authedHttp(`${C}/dsa/${id}`, dsaItemSchema, { method: "PUT", body });
export const deleteDsa = (id: string) => authedHttp(`${C}/dsa/${id}`, null, { method: "DELETE" });

export const listProjects = (signal?: AbortSignal) => authedHttp(`${C}/projects`, projectListSchema, { signal }).then((r) => r.items);
export const createProject = (body: ProjectInput) => authedHttp(`${C}/projects`, projectSchema, { method: "POST", body });
export const deleteProject = (id: string) => authedHttp(`${C}/projects/${id}`, null, { method: "DELETE" });

export const listOpps = (signal?: AbortSignal) => authedHttp(`${C}/opportunities`, opportunityListSchema, { signal }).then((r) => r.items);
export const createOpp = (body: OpportunityInput) => authedHttp(`${C}/opportunities`, opportunitySchema, { method: "POST", body });
export const setOppStatus = (id: string, status: string, note: string) => authedHttp(`${C}/opportunities/${id}/status`, opportunitySchema, { method: "PUT", body: { status, note } });
export const deleteOpp = (id: string) => authedHttp(`${C}/opportunities/${id}`, null, { method: "DELETE" });
