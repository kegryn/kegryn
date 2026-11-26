import "server-only";

const SESSION_JWT_DURATION_MINUTES = 5;
const STYTCH_REQUEST_TIMEOUT_MS = 10_000;

type StytchSessionResponse = {
  session_jwt: string;
};

type StytchErrorResponse = {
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

function getStytchConfig() {
  const projectId = process.env.STYTCH_PROJECT_ID;
  const secret = process.env.STYTCH_SECRET;

  if (!projectId || !secret) {
    throw new Error(
      "STYTCH_PROJECT_ID and STYTCH_SECRET must be configured.",
    );
  }

  const baseUrl = projectId.startsWith("project-test-")
    ? "https://test.stytch.com"
    : projectId.startsWith("project-live-")
      ? "https://api.stytch.com"
      : null;

  if (!baseUrl) {
    throw new Error(
      "STYTCH_PROJECT_ID must use a Stytch test or live project ID.",
    );
  }

  return {
    authorization: `Basic ${Buffer.from(`${projectId}:${secret}`).toString("base64")}`,
    baseUrl,
  };
}

/**
 * Exchanges a Stytch session token for a short-lived session JWT.
 * Call this from a Route Handler or Server Action so the returned JWT
 * can be persisted with attachSessionCookies.
 */
export async function authenticateSession(
  sessionToken: string,
): Promise<StytchSessionResponse> {
  if (!sessionToken) {
    throw new Error("A Stytch session token is required.");
  }

  const { authorization, baseUrl } = getStytchConfig();
  const response = await fetch(`${baseUrl}/v1/sessions/authenticate`, {
    method: "POST",
    headers: {
      Authorization: authorization,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({
      session_token: sessionToken,
      session_duration_minutes: SESSION_JWT_DURATION_MINUTES,
    }),
    cache: "no-store",
    signal: AbortSignal.timeout(STYTCH_REQUEST_TIMEOUT_MS),
  });

  const payload = (await response.json()) as
    | StytchSessionResponse
    | StytchErrorResponse;

  if (!response.ok) {
    const error = payload as StytchErrorResponse;
    throw new StytchApiError(
      error.error_message ?? "Stytch session authentication failed.",
      response.status,
      error.error_type,
    );
  }

  if (!("session_jwt" in payload) || !payload.session_jwt) {
    throw new StytchApiError(
      "Stytch returned a response without a session JWT.",
      response.status,
    );
  }

  return { session_jwt: payload.session_jwt };
}
