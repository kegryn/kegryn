import type { components, operations } from "@kegryn/api";
import { z } from "zod";
import { contract } from "@/lib/api/client";
import { ApiError } from "@/lib/api/error";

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
}) satisfies z.ZodType<Session>;
export type Session = components["schemas"]["Session"];

export async function currentSession(signal: AbortSignal) {
  try {
    return await contract(
      session,
      (api, options) => api.GET("/v1/auth/sessions/current", options),
      signal,
    );
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) return null;
    throw error;
  }
}

export function listSessions(
  query: operations["listSessions"]["parameters"]["query"] = {},
  signal?: AbortSignal,
) {
  return contract(
    z.object({
      success: z.literal(true),
      data: z.array(session),
      pagination: z.object({
        limit: z.number(),
        offset: z.number(),
        has_more: z.boolean(),
      }),
    }),
    (api, options) =>
      api.GET("/v1/auth/sessions", { ...options, params: { query } }),
    signal,
  );
}

export function revokeSession(target: string) {
  const id =
    target === "all" || target === "current" ? target : z.uuid().parse(target);
  return contract(z.undefined(), (api, options) => {
    if (id === "current")
      return api.DELETE("/v1/auth/sessions/current", options);
    if (id === "all") return api.DELETE("/v1/auth/sessions", options);
    return api.DELETE("/v1/auth/sessions/{id}", {
      ...options,
      params: { path: { id } },
    });
  });
}
