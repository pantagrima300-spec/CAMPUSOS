import {
  departmentSchema,
  listOf,
  profileSchema,
  programmeSchema,
  universitySchema,
  type Department,
  type Profile,
  type Programme,
  type University,
  type WorkspaceInput,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

export const searchUniversities = async (q: string, signal?: AbortSignal): Promise<University[]> =>
  (await authedHttp(`/universities?q=${encodeURIComponent(q)}`, listOf(universitySchema), { signal })).items;

export const createUniversity = (name: string): Promise<University> =>
  authedHttp("/universities", universitySchema, { method: "POST", body: { name } });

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
