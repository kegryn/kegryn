import { NextRequest, NextResponse } from "next/server";

import { getConsoleUrl, sendEmailMagicLink } from "@/lib/stytch";

export async function POST(request: NextRequest) {
  try {
    if (request.headers.get("origin") !== getConsoleUrl().origin) {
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
      getConsoleUrl(),
    ).toString();

    await sendEmailMagicLink(email, callbackUrl);

    return NextResponse.json(
      {
        message:
          "If the address can receive a sign-in link, one will be sent.",
      },
      { status: 202 },
    );
  } catch {
    return NextResponse.json(
      { error: "Unable to send a sign-in link right now." },
      { status: 502 },
    );
  }
}
