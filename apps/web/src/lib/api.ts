import { healthResponseSchema, type HealthResponse } from "@campusos/api-contracts";
import { ApiRequestError, http } from "./http";

export { ApiRequestError };

export async function fetchHealth(signal?: AbortSignal): Promise<HealthResponse> {
  try {
    return await http("/health", healthResponseSchema, { signal });
  } catch (e) {
    if (e instanceof ApiRequestError && e.status === 503) {
      return { status: "degraded", version: "unknown" };
    }
    throw e;
  }
}
