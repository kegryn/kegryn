import { NextResponse } from "next/server";

import {
  getConsoleUrl,
  getOAuthStartUrl,
  type OAuthProvider,
} from "@/lib/stytch";

const providers = new Set<OAuthProvider>(["google", "github"]);

export async function GET(
  _request: Request,
  context: { params: Promise<{ provider: string }> },
) {
  const { provider } = await context.params;

  if (!providers.has(provider as OAuthProvider)) {
    return NextResponse.json(
      { error: "Unsupported OAuth provider." },
      { status: 404 },
    );
  }

  try {
    const callbackUrl = new URL(
      "/api/auth/callback",
      getConsoleUrl(),
    ).toString();
    const redirectUrl = getOAuthStartUrl(
      provider as OAuthProvider,
      callbackUrl,
    );

    return NextResponse.redirect(redirectUrl);
  } catch {
    return NextResponse.redirect(
      new URL("/login?error=oauth_unavailable", getConsoleUrl()),
    );
  }
}
