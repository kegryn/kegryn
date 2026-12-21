"use client";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";
import { refreshSession } from "@/hooks/use-session";
import { request } from "@/lib/api/client";
import { ApiError } from "@/lib/api/error";
import { keys } from "@/lib/query/keys";
import { method } from "./session";

const flow = z.object({
  state: z.enum([
    "identify",
    "method",
    "password",
    "email_verification",
    "registration",
    "recovery",
    "completed",
    "cancelled",
  ]),
  version: z.number().int().positive(),
  expires_at: z.iso.datetime({ offset: true }).optional(),
  email: z.string().optional(),
  method: method.optional(),
  recovery: z.boolean().optional(),
});
export type Flow = z.infer<typeof flow>;
type Command =
  | { action: "start"; email?: string }
  | ({ version: number } & (
      | { action: "identify"; email: string }
      | { action: "method"; method: z.infer<typeof method> }
      | { action: "password" | "reset"; password: string }
      | { action: "verify"; code: string }
      | { action: "register"; name: string; password?: string }
      | { action: "otp" | "resend" | "recover" | "cancel" }
    ));

const paths = {
  start: "/auth/flows",
  identify: "/auth/flows/identify",
  method: "/auth/flows/method",
  password: "/auth/flows/password",
  register: "/auth/flows/register",
  cancel: "/auth/flows/current",
  otp: "/auth/challenges",
  verify: "/auth/challenges/verify",
  resend: "/auth/challenges/resend",
  recover: "/auth/recovery",
  reset: "/auth/recovery/reset",
} as const;

async function restore(signal: AbortSignal) {
  try {
    return (
      (await request("GET", paths.cancel, flow.optional(), { signal })) ?? null
    );
  } catch (error) {
    if (error instanceof ApiError && [401, 410].includes(error.status))
      return null;
    throw error;
  }
}

export function useAuthFlow() {
  const client = useQueryClient();
  const current = useQuery({
    queryKey: keys.flow,
    queryFn: ({ signal }) => restore(signal),
    staleTime: 0,
    gcTime: 0,
  });

  // Never put a submitted password or OTP in the mutation cache.
  async function advance({ action, ...body }: Command) {
    const queryKey = keys.flow;
    await client.cancelQueries({ queryKey });
    try {
      const result = await request(
        action === "cancel" ? "DELETE" : "POST",
        paths[action],
        flow,
        { body },
      );
      await client.cancelQueries({ queryKey });
      if (result.state === "completed") {
        await refreshSession(client);
      } else {
        client.setQueryData(
          queryKey,
          result.state === "cancelled" ? null : result,
        );
      }
      return result;
    } catch (error) {
      if (error instanceof ApiError) {
        const committed = flow.safeParse(error.flow);
        if (committed.success) client.setQueryData(queryKey, committed.data);
        else if (error.status === 410) client.setQueryData(queryKey, null);
        else if (error.status === 409 || error.status === 0)
          await client.invalidateQueries({ queryKey });
      }
      throw error;
    }
  }
  return { current, advance };
}
