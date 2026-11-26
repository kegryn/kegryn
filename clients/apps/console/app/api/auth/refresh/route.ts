import { NextRequest, NextResponse } from "next/server";

import {
  attachSessionCookies,
  clearSessionCookies,
  getSessionCookies,
} from "@/lib/cookies";
import { authenticateSession, getConsoleUrl } from "@/lib/stytch";

export async function POST(request: NextRequest) {
  if (request.headers.get("origin") !== getConsoleUrl().origin) {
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

  try {
    const { session_jwt: sessionJwt } =
      await authenticateSession(sessionToken);
    const response = NextResponse.json({ refreshed: true });

    attachSessionCookies(response, sessionToken, sessionJwt);

    return response;
  } catch {
    const response = NextResponse.json(
      { error: "Unauthenticated." },
      { status: 401 },
    );
    clearSessionCookies(response);

    return response;
  }
}
