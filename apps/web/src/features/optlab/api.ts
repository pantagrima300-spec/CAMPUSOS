import {
  optlabExperimentSchema,
  optlabListSchema,
  optlabMetaSchema,
  type OptlabInput,
} from "@campusos/api-contracts";
import { authedDownload, authedHttp } from "../../lib/session";

export const keys = {
  meta: ["optlab", "meta"] as const,
  list: ["optlab", "list"] as const,
  one: (id: string) => ["optlab", "one", id] as const,
};

export const getMeta = (signal?: AbortSignal) => authedHttp("/optlab/meta", optlabMetaSchema, signal ? { signal } : {});
export const listExperiments = (signal?: AbortSignal) => authedHttp("/optlab/experiments", optlabListSchema, signal ? { signal } : {});
export const getExperiment = (id: string, signal?: AbortSignal) => authedHttp(`/optlab/experiments/${id}`, optlabExperimentSchema, signal ? { signal } : {});
export const createExperiment = (input: OptlabInput) => authedHttp("/optlab/experiments", optlabExperimentSchema, { method: "POST", body: input });
export const deleteExperiment = (id: string) => authedHttp(`/optlab/experiments/${id}`, null, { method: "DELETE" });

export type ExportKind = { format: "json" } | { format: "csv"; table: "results" | "paired" | "convergence" };
export const exportPath = (id: string, k: ExportKind) =>
  `/optlab/experiments/${id}/export?format=${k.format}${k.format === "csv" ? `&table=${k.table}` : ""}`;

/** Downloads an export through the authenticated client and hands it to the browser as a file. */
export async function downloadExport(id: string, k: ExportKind): Promise<void> {
  const blob = await authedDownload(exportPath(id, k));
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = k.format === "json" ? `optlab-${id.slice(0, 8)}.json` : `optlab-${id.slice(0, 8)}-${k.table}.csv`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}
