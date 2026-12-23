import { optlabExperimentSchema, optlabListSchema, optlabMetaSchema, type OptlabInput } from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const P = "/optlab";
export const getMeta = (signal?: AbortSignal) => authedHttp(`${P}/meta`, optlabMetaSchema, { signal });
export const listExperiments = (signal?: AbortSignal) => authedHttp(`${P}/experiments`, optlabListSchema, { signal });
export const getExperiment = (id: string, signal?: AbortSignal) => authedHttp(`${P}/experiments/${id}`, optlabExperimentSchema, { signal });
export const createExperiment = (body: OptlabInput) => authedHttp(`${P}/experiments`, optlabExperimentSchema, { method: "POST", body });
export const deleteExperiment = (id: string) => authedHttp(`${P}/experiments/${id}`, null, { method: "DELETE" });
