import "server-only";

export const SESSION_DURATION_MINUTES = 60 * 24 * 7;
const REQUEST_TIMEOUT_MS = 10_000;

export type OAuthProvider = "google" | "github";

type SessionResponse = { session_token: string; session_jwt: string };
type StytchPayload = Record<string, unknown> & {
  error_type?: string;
  error_message?: string;
};

export class StytchApiError extends Error {
  constructor(message: string, readonly status: number, readonly errorType?: string) {
    super(message);
    this.name = "StytchApiError";
  }
}

function getEnvironment() {
  const projectId = process.env.STYTCH_PROJECT_ID;
  const secret = process.env.STYTCH_SECRET;
  if (!projectId || !secret) throw new Error("STYTCH_PROJECT_ID and STYTCH_SECRET must be configured.");
  const baseUrl = projectId.startsWith("project-test-") ? "https://test.stytch.com" : projectId.startsWith("project-live-") ? "https://api.stytch.com" : null;
  if (!baseUrl) throw new Error("STYTCH_PROJECT_ID must be a Stytch test or live project ID.");
  return { baseUrl, authorization: `Basic ${Buffer.from(`${projectId}:${secret}`).toString("base64")}` };
}

export function getConsoleUrl(): URL {
  const configured = process.env.CONSOLE_URL;
  if (!configured) throw new Error("CONSOLE_URL must be configured.");
  const url = new URL(configured);
  if (url.username || url.password || url.pathname !== "/" || url.search || url.hash) throw new Error("CONSOLE_URL must be an origin without credentials or a path.");
  if (process.env.NODE_ENV === "production" && url.protocol !== "https:") throw new Error("CONSOLE_URL must use HTTPS in production.");
  return url;
}

async function stytchRequest(path: string, body: Record<string, unknown>): Promise<StytchPayload> {
  const { baseUrl, authorization } = getEnvironment();
  const response = await fetch(`${baseUrl}${path}`, {
    method: "POST",
    headers: { Authorization: authorization, "Content-Type": "application/json" },
    body: JSON.stringify(body), cache: "no-store", signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  let payload: StytchPayload;
  try { payload = (await response.json()) as StytchPayload; }
  catch { throw new StytchApiError("Stytch returned an invalid response.", response.status); }
  if (!response.ok) throw new StytchApiError(payload.error_message ?? "Stytch request failed.", response.status, payload.error_type);
  return payload;
}

function asSession(payload: StytchPayload): SessionResponse {
  if (typeof payload.session_token !== "string" || typeof payload.session_jwt !== "string") throw new StytchApiError("Stytch returned an incomplete session response.", 502);
  return { session_token: payload.session_token, session_jwt: payload.session_jwt };
}

export async function authenticateSession(sessionToken: string): Promise<{ session_jwt: string }> {
  if (!sessionToken) throw new Error("A Stytch session token is required.");
  const payload = await stytchRequest("/v1/sessions/authenticate", { session_token: sessionToken, session_duration_minutes: SESSION_DURATION_MINUTES });
  if (typeof payload.session_jwt !== "string") throw new StytchApiError("Stytch returned a response without a session JWT.", 502);
  return { session_jwt: payload.session_jwt };
}

export async function authenticateOAuthToken(token: string): Promise<SessionResponse> {
  return asSession(await stytchRequest("/v1/oauth/authenticate", { token, session_duration_minutes: SESSION_DURATION_MINUTES }));
}

export async function authenticateMagicLinkToken(token: string): Promise<SessionResponse> {
  return asSession(await stytchRequest("/v1/magic_links/authenticate", { token, session_duration_minutes: SESSION_DURATION_MINUTES }));
}

export async function sendEmailMagicLink(email: string, callbackUrl: string): Promise<void> {
  await stytchRequest("/v1/magic_links/email/login_or_create", { email, login_magic_link_url: callbackUrl, signup_magic_link_url: callbackUrl });
}

export async function revokeSession(sessionToken: string): Promise<void> {
  if (sessionToken) await stytchRequest("/v1/sessions/revoke", { session_token: sessionToken });
}

export async function startOAuth(provider: OAuthProvider, callbackUrl: string): Promise<string> {
  const projectId = process.env.STYTCH_PROJECT_ID;
  const publicToken = process.env.STYTCH_PUBLIC_TOKEN;
  if (!projectId || !publicToken) throw new Error("STYTCH_PROJECT_ID and STYTCH_PUBLIC_TOKEN must be configured.");
  const baseUrl = projectId.startsWith("project-test-") ? "https://test.stytch.com" : projectId.startsWith("project-live-") ? "https://api.stytch.com" : null;
  if (!baseUrl) throw new Error("STYTCH_PROJECT_ID must use a Stytch test or live project ID.");
  const endpoint = new URL(`/v1/public/oauth/${provider}/start`, baseUrl);
  endpoint.searchParams.set("public_token", publicToken);
  const response = await fetch(endpoint, {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ login_redirect_url: callbackUrl, signup_redirect_url: callbackUrl }),
    cache: "no-store", signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  let payload: { url?: string; error_message?: string; error_type?: string };
  try { payload = (await response.json()) as typeof payload; }
  catch { throw new StytchApiError("Stytch returned an invalid OAuth start response.", response.status); }
  if (!response.ok || typeof payload.url !== "string") throw new StytchApiError(payload.error_message ?? "Unable to start OAuth authentication.", response.status, payload.error_type);
  const redirect = new URL(payload.url);
  if (redirect.protocol !== "https:" || !["stytch.com", "stytch.dev"].some((domain) => redirect.hostname === domain || redirect.hostname.endsWith(`.${domain}`))) throw new StytchApiError("Stytch returned an invalid OAuth redirect URL.", 502);
  return redirect.toString();
}
