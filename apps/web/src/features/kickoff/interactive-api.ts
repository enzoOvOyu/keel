import { csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";

export const defaultPlanningPolicy: components["schemas"]["KickoffPlanningPolicy"] =
  {
    power_basis: "maximum",
    power_reserve_ratio: 0.3,
    require_n_minus_one: false,
    service_slack_m: 1,
    maximum_extra_slack_m: 3,
    reserve_u: 0,
  };

export function newPlanningID() {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();

  // 外部 HTTP 可使用 getRandomValues，但浏览器不会开放 randomUUID。
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = Array.from(bytes, (byte) =>
    byte.toString(16).padStart(2, "0"),
  ).join("");
  return [
    hex.slice(0, 8),
    hex.slice(8, 12),
    hex.slice(12, 16),
    hex.slice(16, 20),
    hex.slice(20),
  ].join("-");
}

export const planningHeaders = () => ({
  "X-Project-ID": window.location.pathname.split("/")[2],
  ...(new URLSearchParams(window.location.search).get("deployment_id")
    ? {
        "X-Deployment-ID": new URLSearchParams(window.location.search).get(
          "deployment_id",
        )!,
      }
    : {}),
  ...csrfHeaders(),
  "Idempotency-Key": newPlanningID(),
});
