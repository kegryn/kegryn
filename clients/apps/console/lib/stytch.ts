import "server-only";

import { Client } from "stytch";

export const SESSION_DURATION_MINUTES = 60 * 24 * 7;

export type OAuthProvider = "google" | "github";

let stytchClient: Client | undefined;

function getStytchClient(): Client {
  if (stytchClient) {
    return stytchClient;
  }

  const projectId = process.env.STYTCH_PROJECT_ID;
  const secret = process.env.STYTCH_SECRET;

  if (!projectId || !secret) {
    throw new Error("STYTCH_PROJECT_ID and STYTCH_SECRET must be configured.");
  }

  stytchClient = new Client({
    project_id: projectId,
    secret,
  });

  return stytchClient;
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

export async function authenticateSession(sessionToken: string): Promise<{
  session_jwt: string;
}> {
  if (!sessionToken) {
    throw new Error("A Stytch session token is required.");
  }

  const response = await getStytchClient().sessions.authenticate({
    session_token: sessionToken,
    session_duration_minutes: SESSION_DURATION_MINUTES,
  });

  return { session_jwt: response.session_jwt };
}

export async function authenticateOAuthToken(token: string) {
  if (!token) {
    throw new Error("An OAuth authentication token is required.");
  }

  const response = await getStytchClient().oauth.authenticate({
    token,
    session_duration_minutes: SESSION_DURATION_MINUTES,
  });

  return {
    session_token: response.session_token,
    session_jwt: response.session_jwt,
  };
}

export async function authenticateMagicLinkToken(token: string) {
  if (!token) {
    throw new Error("A Magic Link authentication token is required.");
  }

  const response = await getStytchClient().magicLinks.authenticate({
    token,
    session_duration_minutes: SESSION_DURATION_MINUTES,
  });

  return {
    session_token: response.session_token,
    session_jwt: response.session_jwt,
  };
}

export async function sendEmailMagicLink(
  email: string,
  callbackUrl: string,
): Promise<void> {
  await getStytchClient().magicLinks.email.loginOrCreate({
    email,
    login_magic_link_url: callbackUrl,
    signup_magic_link_url: callbackUrl,
  });
}

export async function revokeSession(sessionToken: string): Promise<void> {
  if (!sessionToken) {
    return;
  }

  await getStytchClient().sessions.revoke({
    session_token: sessionToken,
  });
}

/**
 * Builds Stytch's public OAuth start URL.
 *
 * The browser navigates to this URL before Stytch redirects to the selected
 * identity provider. OAuth token authentication remains server-side.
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

  const baseUrl = projectId.startsWith("project-test-")
    ? "https://test.stytch.com"
    : projectId.startsWith("project-live-")
      ? "https://api.stytch.com"
      : null;

  if (!baseUrl) {
    throw new Error(
      "STYTCH_PROJECT_ID must be a Stytch test or live project ID.",
    );
  }

  const url = new URL(`/v1/public/oauth/${provider}/start`, baseUrl);

  url.searchParams.set("public_token", publicToken);
  url.searchParams.set("login_redirect_url", callbackUrl);
  url.searchParams.set("signup_redirect_url", callbackUrl);

  return url;
}
