import { NextRequest, NextResponse } from "next/server";

import { env } from "@/env";
import { attachSessionCookies } from "@/lib/cookies";
import { stytchClient } from "@/lib/stytch";

const SESSION_DURATION_MINUTES = 60 * 24 * 7;

export async function GET(request: NextRequest) {
  const token = request.nextUrl.searchParams.get("token");
  const tokenType = request.nextUrl.searchParams.get("stytch_token_type");
  const consoleUrl = new URL(env.CONSOLE_URL);

  if (!token || token.length > 4096) {
    return NextResponse.redirect(
      new URL("/login?error=invalid_authentication", consoleUrl),
    );
  }

  const session =
    tokenType === "oauth"
      ? await stytchClient.oauth.authenticate({
          token,
          session_duration_minutes: SESSION_DURATION_MINUTES,
        })
      : tokenType === "magic_links"
        ? await stytchClient.magicLinks.authenticate({
            token,
            session_duration_minutes: SESSION_DURATION_MINUTES,
          })
        : null;

  if (!session) {
    return NextResponse.redirect(
      new URL("/login?error=invalid_authentication", consoleUrl),
    );
  }

  const response = NextResponse.redirect(new URL("/", consoleUrl));

  attachSessionCookies(
    response,
    session.session_token,
    session.session_jwt,
  );

  return response;
}
