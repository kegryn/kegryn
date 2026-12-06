import "server-only";

import { env } from "@/env";
import { createSessionRevocationAssertion } from "@/server/identity";

const REVOCATION_TIMEOUT_MS = 5_000;

export async function propagateSessionRevocation(sessionId: string): Promise<void> {
  const assertion = createSessionRevocationAssertion(sessionId);
  const backendURL = new URL("/internal/auth/session-revocations", env.BACKEND_URL);

  const response = await fetch(backendURL, {
    method: "POST",
    headers: {
      authorization: `Bearer ${assertion}`
    },
    cache: "no-store",
    redirect: "manual",
    signal: AbortSignal.timeout(REVOCATION_TIMEOUT_MS)
  });

  if (!response.ok) {
    throw new Error(
      `Backend session revocation failed with status ${response.status}.`
    );
  }
}
