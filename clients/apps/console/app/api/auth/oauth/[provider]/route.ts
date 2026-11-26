import { env } from "@/env";
import { NextResponse } from "next/server";

const providers = new Set(["google", "github"]);

export async function GET(
  _request: Request,
  context: { params: Promise<{ provider: string }> },
) {
  const { provider } = await context.params;

  if (!providers.has(provider)) {
    return NextResponse.json(
      { error: "Unsupported OAuth provider." },
      { status: 404 },
    );
  }

  const projectId = env.STYTCH_PROJECT_ID;
  const publicToken = env.STYTCH_PUBLIC_TOKEN;
  const baseUrl = projectId.startsWith("project-test-")
    ? "https://test.stytch.com"
    : "https://api.stytch.com";

  const callbackUrl = new URL(
    "/api/auth/callback",
    env.CONSOLE_URL,
  ).toString();

  const redirectUrl = new URL(
    `/v1/public/oauth/${provider}/start`,
    baseUrl,
  );

  redirectUrl.searchParams.set("public_token", publicToken);
  redirectUrl.searchParams.set("login_redirect_url", callbackUrl);
  redirectUrl.searchParams.set("signup_redirect_url", callbackUrl);

  return NextResponse.redirect(redirectUrl);
}
