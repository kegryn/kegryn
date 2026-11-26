import { NextRequest, NextResponse } from "next/server";

import { env } from "@/env";
import { stytchClient } from "@/lib/stytch";

export async function POST(request: NextRequest) {
  if (request.headers.get("origin") !== new URL(env.CONSOLE_URL).origin) {
    return NextResponse.json({ error: "Forbidden." }, { status: 403 });
  }

  if (!request.headers.get("content-type")?.includes("application/json")) {
    return NextResponse.json(
      { error: "Expected application/json." },
      { status: 415 },
    );
  }

  const body: unknown = await request.json();

  if (
    typeof body !== "object" ||
    body === null ||
    !("email" in body) ||
    typeof body.email !== "string"
  ) {
    return NextResponse.json(
      { error: "A valid email address is required." },
      { status: 400 },
    );
  }

  const email = body.email.trim();

  if (email.length > 254 || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    return NextResponse.json(
      { error: "A valid email address is required." },
      { status: 400 },
    );
  }

  const callbackUrl = new URL(
    "/api/auth/callback",
    env.CONSOLE_URL,
  ).toString();

  await stytchClient.magicLinks.email.loginOrCreate({
    email,
    login_magic_link_url: callbackUrl,
    signup_magic_link_url: callbackUrl,
  });

  return NextResponse.json(
    {
      message:
        "If the address can receive a sign-in link, one will be sent.",
    },
    { status: 202 },
  );
}
