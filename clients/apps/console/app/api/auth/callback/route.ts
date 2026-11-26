import { NextRequest, NextResponse } from "next/server";

import { attachSessionCookies } from "@/lib/cookies";
import {
  authenticateMagicLinkToken,
  authenticateOAuthToken,
  getConsoleUrl,
} from "@/lib/stytch";

export async function GET(request: NextRequest) {
  const token = request.nextUrl.searchParams.get("token");
  const tokenType = request.nextUrl.searchParams.get("stytch_token_type");
  const consoleUrl = getConsoleUrl();

  if (!token || token.length > 4096) {
    return NextResponse.redirect(
      new URL("/login?error=invalid_authentication", consoleUrl),
    );
  }

  try {
    const session =
      tokenType === "oauth"
        ? await authenticateOAuthToken(token)
        : tokenType === "magic_links"
          ? await authenticateMagicLinkToken(token)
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
  } catch {
    return NextResponse.redirect(
      new URL("/login?error=authentication_failed", consoleUrl),
    );
  }
}
