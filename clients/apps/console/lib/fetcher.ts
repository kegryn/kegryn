import "server-only";

import { getSessionCookies } from "./cookies";

export class BackendApiAuthenticationError extends Error {
  constructor(message = "A valid Stytch session JWT is required.") {
    super(message);
    this.name = "BackendApiAuthenticationError";
  }
}

function getBackendUrl(path: string): URL {
  const configuredUrl = process.env.BACKEND_URL;

  if (!configuredUrl) {
    throw new Error("BACKEND_URL must be configured.");
  }

  if (!path.startsWith("/") || path.startsWith("//") || path.includes("\\")) {
    throw new Error("backend API paths must be absolute paths on the configured API origin.");
  }

  const baseUrl = new URL(configuredUrl);

  if (baseUrl.username || baseUrl.password) {
    throw new Error("BACKEND_URL must not contain credentials.");
  }

  if (process.env.NODE_ENV === "production" && baseUrl.protocol !== "https:") {
    throw new Error("BACKEND_URL must use HTTPS in production.");
  }

  const requestUrl = new URL(path, baseUrl);

  if (requestUrl.origin !== baseUrl.origin) {
    throw new Error("backend API requests must stay on the configured API origin.");
  }

  return requestUrl;
}

/**
 * Server-only helper for authenticated requests from the Console BFF to Go.
 * Session renewal is explicit: use authenticateSession in a Route Handler or
 * Server Action, then persist the renewed JWT with attachSessionCookies.
 */
export async function fetchBackendApi(
  path: string,
  init: RequestInit = {},
): Promise<Response> {
  const { sessionJwt } = await getSessionCookies();

  if (!sessionJwt) {
    throw new BackendApiAuthenticationError();
  }

  const headers = new Headers(init.headers);
  headers.set("Authorization", `Bearer ${sessionJwt}`);

  if (init.body !== undefined && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  return fetch(getBackendUrl(path), {
    ...init,
    headers,
    cache: "no-store",
  });
}
