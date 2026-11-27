import "server-only";

import { cookies } from "next/headers";
import { NextResponse } from "next/server";

export const SESSION_COOKIE_NAME = "stytch_session";
export const SESSION_JWT_COOKIE_NAME = "stytch_session_jwt";

export const SESSION_DURATION_SECONDS = 60 * 60 * 24 * 7;
export const SESSION_JWT_DURATION_SECONDS = 60 * 5;

const isProduction = process.env.NODE_ENV === "production";

const sessionCookieOptions = {
  httpOnly: true,
  secure: isProduction,
  sameSite: "lax" as const,
  path: "/",
};

export type SessionCookies = {
  sessionToken?: string;
  sessionJwt?: string;
};

export async function getSessionCookies(): Promise<SessionCookies> {
  const cookieStore = await cookies();

  return {
    sessionToken: cookieStore.get(SESSION_COOKIE_NAME)?.value,
    sessionJwt: cookieStore.get(SESSION_JWT_COOKIE_NAME)?.value,
  };
}

export function attachSessionCookies(
  response: NextResponse,
  sessionToken: string,
  sessionJwt: string,
): void {
  response.cookies.set(SESSION_COOKIE_NAME, sessionToken, {
    ...sessionCookieOptions,
    maxAge: SESSION_DURATION_SECONDS,
  });

  response.cookies.set(SESSION_JWT_COOKIE_NAME, sessionJwt, {
    ...sessionCookieOptions,
    maxAge: SESSION_JWT_DURATION_SECONDS,
  });
}

export function clearSessionCookies(response: NextResponse): void {
  response.cookies.set(SESSION_COOKIE_NAME, "", {
    ...sessionCookieOptions,
    maxAge: 0,
  });

  response.cookies.set(SESSION_JWT_COOKIE_NAME, "", {
    ...sessionCookieOptions,
    maxAge: 0,
  });
}
