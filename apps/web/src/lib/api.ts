import { healthResponseSchema, type HealthResponse } from "@campusos/api-contracts";
import { ApiRequestError, http } from "./http";

export { ApiRequestError };

/**
 * The readiness endpoint returns a valid health body with HTTP 503 when the
 * database is down, so a 503 carrying a health body is a result, not an error.
 */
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
