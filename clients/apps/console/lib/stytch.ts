import "server-only";

export const SESSION_DURATION_MINUTES = 60 * 24 * 7;

const REQUEST_TIMEOUT_MS = 10_000;

const STYTCH_TEST_BASE_URL = "https://test.stytch.com";
const STYTCH_LIVE_BASE_URL = "https://api.stytch.com";

export type OAuthProvider = "google" | "github";

type SessionResponse = {
  session_token: string;
  session_jwt: string;
};

type StytchPayload = Record<string, unknown> & {
  error_type?: string;
  error_message?: string;
};

export class StytchApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly errorType?: string,
  ) {
    super(message);
    this.name = "StytchApiError";
  }
}

function getStytchBaseUrl(projectId: string): string {
  if (projectId.startsWith("project-test-")) {
    return STYTCH_TEST_BASE_URL;
  }

  if (projectId.startsWith("project-live-")) {
    return STYTCH_LIVE_BASE_URL;
  }

  throw new Error(
    "STYTCH_PROJECT_ID must be a Stytch test or live project ID.",
  );
}

function getEnvironment() {
  const projectId = process.env.STYTCH_PROJECT_ID;
  const secret = process.env.STYTCH_SECRET;

  if (!projectId || !secret) {
    throw new Error(
      "STYTCH_PROJECT_ID and STYTCH_SECRET must be configured.",
    );
  }

  const baseUrl = getStytchBaseUrl(projectId);
  const credentials = Buffer.from(`${projectId}:${secret}`).toString(
    "base64",
  );

  return {
    baseUrl,
    authorization: `Basic ${credentials}`,
  };
}

export function getConsoleUrl(): URL {
  const configuredUrl = process.env.CONSOLE_URL;

  if (!configuredUrl) {
    throw new Error("CONSOLE_URL must be configured.");
  }

  const url = new URL(configuredUrl);

  if (
    url.username ||
    url.password ||
    url.pathname !== "/" ||
    url.search ||
    url.hash
  ) {
    throw new Error(
      "CONSOLE_URL must be an origin without credentials or a path.",
    );
  }

  if (
    process.env.NODE_ENV === "production" &&
    url.protocol !== "https:"
  ) {
    throw new Error("CONSOLE_URL must use HTTPS in production.");
  }

  return url;
}

async function stytchRequest(
  path: string,
  body: Record<string, unknown>,
): Promise<StytchPayload> {
  const { baseUrl, authorization } = getEnvironment();

  const response = await fetch(`${baseUrl}${path}`, {
    method: "POST",
    headers: {
      Authorization: authorization,
      "Content-Type": "application/json",
    },
    body: JSON.stringify(body),
    cache: "no-store",
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });

  let payload: StytchPayload;

  try {
    payload = (await response.json()) as StytchPayload;
  } catch {
    throw new StytchApiError(
      "Stytch returned an invalid response.",
      response.status,
    );
  }

  if (!response.ok) {
    throw new StytchApiError(
      payload.error_message ?? "Stytch request failed.",
      response.status,
      payload.error_type,
    );
  }

  return payload;
}

function asSession(payload: StytchPayload): SessionResponse {
  if (
    typeof payload.session_token !== "string" ||
    typeof payload.session_jwt !== "string"
  ) {
    throw new StytchApiError(
      "Stytch returned an incomplete session response.",
      502,
    );
  }

  return {
    session_token: payload.session_token,
    session_jwt: payload.session_jwt,
  };
}

export async function authenticateSession(
  sessionToken: string,
): Promise<{ session_jwt: string }> {
  if (!sessionToken) {
    throw new Error("A Stytch session token is required.");
  }

  const payload = await stytchRequest("/v1/sessions/authenticate", {
    session_token: sessionToken,
    session_duration_minutes: SESSION_DURATION_MINUTES,
  });

  if (typeof payload.session_jwt !== "string") {
    throw new StytchApiError(
      "Stytch returned a response without a session JWT.",
      502,
    );
  }

  return { session_jwt: payload.session_jwt };
}

export async function authenticateOAuthToken(
  token: string,
): Promise<SessionResponse> {
  const payload = await stytchRequest("/v1/oauth/authenticate", {
    token,
    session_duration_minutes: SESSION_DURATION_MINUTES,
  });

  return asSession(payload);
}

export async function authenticateMagicLinkToken(
  token: string,
): Promise<SessionResponse> {
  const payload = await stytchRequest("/v1/magic_links/authenticate", {
    token,
    session_duration_minutes: SESSION_DURATION_MINUTES,
  });

  return asSession(payload);
}

export async function sendEmailMagicLink(
  email: string,
  callbackUrl: string,
): Promise<void> {
  await stytchRequest("/v1/magic_links/email/login_or_create", {
    email,
    login_magic_link_url: callbackUrl,
    signup_magic_link_url: callbackUrl,
  });
}

export async function revokeSession(sessionToken: string): Promise<void> {
  if (!sessionToken) {
    return;
  }

  await stytchRequest("/v1/sessions/revoke", {
    session_token: sessionToken,
  });
}

/**
 * Builds Stytch's public OAuth start URL.
 *
 * The browser navigates to this URL before Stytch redirects to the selected
 * identity provider.
 */
export function getOAuthStartUrl(
  provider: OAuthProvider,
  callbackUrl: string,
): URL {
  const projectId = process.env.STYTCH_PROJECT_ID;
  const publicToken = process.env.STYTCH_PUBLIC_TOKEN;

  if (!projectId || !publicToken) {
    throw new Error(
      "STYTCH_PROJECT_ID and STYTCH_PUBLIC_TOKEN must be configured.",
    );
  }

  const baseUrl = getStytchBaseUrl(projectId);
  const url = new URL(`/v1/public/oauth/${provider}/start`, baseUrl);

  url.searchParams.set("public_token", publicToken);
  url.searchParams.set("login_redirect_url", callbackUrl);
  url.searchParams.set("signup_redirect_url", callbackUrl);

  return url;
}
