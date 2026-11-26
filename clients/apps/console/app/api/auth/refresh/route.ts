import { NextRequest, NextResponse } from "next/server";

import { env } from "@/env";
import {
  attachSessionCookies,
  clearSessionCookies,
  getSessionCookies,
} from "@/lib/cookies";
import { stytchClient } from "@/lib/stytch";

const SESSION_DURATION_MINUTES = 60 * 24 * 7;

export async function POST(request: NextRequest) {
  if (request.headers.get("origin") !== new URL(env.CONSOLE_URL).origin) {
    return NextResponse.json({ error: "Forbidden." }, { status: 403 });
  }

  const { sessionToken } = await getSessionCookies();

  if (!sessionToken) {
    const response = NextResponse.json(
      { error: "Unauthenticated." },
      { status: 401 },
    );
    clearSessionCookies(response);

    return response;
  }

  const session = await stytchClient.sessions.authenticate({
    session_token: sessionToken,
    session_duration_minutes: SESSION_DURATION_MINUTES,
  });

  const response = NextResponse.json({ refreshed: true });

  attachSessionCookies(
    response,
    sessionToken,
    session.session_jwt,
  );

  return response;
}
