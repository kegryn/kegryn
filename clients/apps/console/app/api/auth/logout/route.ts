import { NextRequest, NextResponse } from "next/server";

import { clearSessionCookies, getSessionCookies } from "@/lib/cookies";
import { getConsoleUrl, revokeSession } from "@/lib/stytch";

export async function POST(request: NextRequest) {
  if (request.headers.get("origin") !== getConsoleUrl().origin) {
    return NextResponse.json({ error: "Forbidden." }, { status: 403 });
  }

  const { sessionToken } = await getSessionCookies();

  if (!sessionToken) {
    const response = new NextResponse(null, { status: 204 });
    clearSessionCookies(response);

    return response;
  }

  try {
    await revokeSession(sessionToken);
  } catch {
    const response = NextResponse.json(
      { error: "Unable to revoke the session. Please retry." },
      { status: 503 },
    );
    clearSessionCookies(response);

    return response;
  }

  const response = new NextResponse(null, { status: 204 });
  clearSessionCookies(response);

  return response;
}
