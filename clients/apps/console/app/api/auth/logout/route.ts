import { NextRequest, NextResponse } from "next/server";

import { env } from "@/env";
import { clearSessionCookies, getSessionCookies } from "@/lib/cookies";
import { stytchClient } from "@/lib/stytch";

export async function POST(request: NextRequest) {
  if (request.headers.get("origin") !== new URL(env.CONSOLE_URL).origin) {
    return NextResponse.json({ error: "Forbidden." }, { status: 403 });
  }

  const { sessionToken } = await getSessionCookies();

  if (sessionToken) {
    await stytchClient.sessions.revoke({
      session_token: sessionToken,
    });
  }

  const response = new NextResponse(null, { status: 204 });
  clearSessionCookies(response);

  return response;
}
