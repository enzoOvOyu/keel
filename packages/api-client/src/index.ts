import createClient from "openapi-fetch";
import type { paths } from "./schema";
let csrf = "";
export function setCSRF(value: string) {
  csrf = value;
}
export const api = createClient<paths>({
  baseUrl: "/api/v1",
  credentials: "same-origin",
});
api.use({
  onRequest({ request }) {
    const project = window.location.pathname.match(/^\/projects\/([^/]+)/)?.[1];
    if (project) {
      request.headers.set("X-Project-ID", project);
      const deployment = new URLSearchParams(window.location.search).get(
        "deployment_id",
      );
      if (deployment) request.headers.set("X-Deployment-ID", deployment);
    }

    if (!["GET", "HEAD"].includes(request.method) && csrf)
      request.headers.set("X-CSRF-Token", csrf);
  },
});
export class APIError extends Error {
  constructor(
    public code: string,
    message?: string,
    public status?: number,
  ) {
    super(message || code);
  }
}
export function unwrap<T>(result: {
  data?: T;
  error?: unknown;
  response?: Response;
}): T {
  if (result.error || result.data === undefined) {
    const error = result.error as
      { code?: string; message?: string } | undefined;
    throw new APIError(
      error?.code || "UNAVAILABLE",
      error?.message,
      result.response?.status,
    );
  }
  return result.data;
}
export function csrfHeaders() {
  return { "X-CSRF-Token": csrf };
}
