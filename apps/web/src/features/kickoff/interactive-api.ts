import { csrfHeaders } from "@keel/api-client/index";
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
  "Idempotency-Key": crypto.randomUUID(),
});
