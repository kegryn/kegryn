import { z } from "zod";
import { request } from "@/lib/api/client";
import { ApiError } from "@/lib/api/error";
import type { PageOptions } from "@/lib/api/types";

export const method = z.enum(["password", "email_otp"]);
const session = z.object({
  id: z.uuid(),
  user_id: z.uuid(),
  authentication_method: method,
  ip_address: z.string().nullable(),
  user_agent: z.string().nullable(),
  authenticated_at: z.iso.datetime({ offset: true }),
  last_seen_at: z.iso.datetime({ offset: true }),
  created_at: z.iso.datetime({ offset: true }),
  expires_at: z.iso.datetime({ offset: true }),
});
export type Session = z.infer<typeof session>;

export async function currentSession(signal: AbortSignal) {
  try {
    return await request("GET", "/auth/sessions/current", session, { signal });
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) return null;
    throw error;
  }
}

export function listSessions(
  query: PageOptions & {
    authentication_method?: Session["authentication_method"];
  } = {},
  signal?: AbortSignal,
) {
  return request(
    "GET",
    "/auth/sessions",
    z.object({
      success: z.literal(true),
      data: z.array(session),
      pagination: z.object({
        limit: z.number(),
        offset: z.number(),
        has_more: z.boolean(),
      }),
    }),
    { query, signal },
  );
}

export function revokeSession(target: string) {
  const path =
    target === "all"
      ? ""
      : target === "current"
        ? "/current"
        : `/${z.uuid().parse(target)}`;
  return request("DELETE", `/auth/sessions${path}`, z.undefined());
}
