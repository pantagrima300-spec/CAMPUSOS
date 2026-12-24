import {
  departmentSchema,
  listOf,
  profileSchema,
  programmeSchema,
  taxonomySchema,
  universityListSchema,
  universitySchema,
  placeListSchema,
  type Department,
  type Profile,
  type Programme,
  type Taxonomy,
  type University,
  type Place,
  type WorkspaceInput,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

export const searchUniversities = async (f: { q?: string; country?: string; state?: string }, signal?: AbortSignal): Promise<{ items: University[]; truncated: boolean }> => {
  const qs = new URLSearchParams();
  if (f.q) qs.set("q", f.q);
  if (f.country) qs.set("country", f.country);
  if (f.state) qs.set("state", f.state);
  const r = await authedHttp(`/universities?${qs.toString()}`, universityListSchema, { signal });
  return { items: r.items, truncated: r.truncated ?? false };
};

export const listCountries = async (): Promise<Place[]> => (await authedHttp("/countries", placeListSchema)).items;
export const listStates = async (country: string): Promise<Place[]> => (await authedHttp(`/states?country=${encodeURIComponent(country)}`, placeListSchema)).items;

export const createUniversity = (name: string, country?: string, state?: string): Promise<University> =>
  authedHttp("/universities", universitySchema, { method: "POST", body: { name, ...(country ? { country } : {}), ...(state ? { state } : {}) } });

export const listDepartments = async (universityId: string): Promise<Department[]> =>
  (await authedHttp(`/universities/${universityId}/departments`, listOf(departmentSchema))).items;

export const createDepartment = (universityId: string, name: string): Promise<Department> =>
  authedHttp(`/universities/${universityId}/departments`, departmentSchema, { method: "POST", body: { name } });

export const listProgrammes = async (departmentId: string): Promise<Programme[]> =>
  (await authedHttp(`/departments/${departmentId}/programmes`, listOf(programmeSchema))).items;

export const createProgramme = (departmentId: string, name: string): Promise<Programme> =>
  authedHttp(`/departments/${departmentId}/programmes`, programmeSchema, { method: "POST", body: { name } });

export const saveWorkspace = (input: WorkspaceInput): Promise<Profile> =>
  authedHttp("/me/workspace", profileSchema, { method: "PUT", body: input });

export const getTaxonomy = (): Promise<Taxonomy> => authedHttp("/taxonomy", taxonomySchema);
