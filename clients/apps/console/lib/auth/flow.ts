"use client";
import type { paths as ApiPaths, components } from "@kegryn/api";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";
import { refreshSession } from "@/hooks/use-session";
import { contract } from "@/lib/api/client";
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
}) satisfies z.ZodType<Flow>;
export type Flow = components["schemas"]["AuthFlow"];
const paths = {
  start: "/v1/auth/flows",
  identify: "/v1/auth/flows/identify",
  method: "/v1/auth/flows/method",
  password: "/v1/auth/flows/password",
  register: "/v1/auth/flows/register",
  cancel: "/v1/auth/flows/current",
  otp: "/v1/auth/challenges",
  verify: "/v1/auth/challenges/verify",
  resend: "/v1/auth/challenges/resend",
  recover: "/v1/auth/recovery",
  reset: "/v1/auth/recovery/reset",
} as const;

type Action = keyof typeof paths;
type Command = {
  [K in Action]: { action: K } & (ApiPaths[(typeof paths)[K]][K extends "cancel"
    ? "delete"
    : "post"] extends {
    requestBody: { content: { "application/json": infer Input } };
  }
    ? Input
    : never);
}[Action];

export function submitFlow(command: Command) {
  const { action, ...body } = command;
  return contract(flow, (api, options) => {
    if (command.action === "cancel") {
      return api.DELETE(paths.cancel, {
        ...options,
        body: { version: command.version },
      });
    }
    return api.POST(paths[command.action], { ...options, body });
  });
}

async function restore(signal: AbortSignal) {
  try {
    return (
      (await contract(
        flow.optional(),
        (api, options) => api.GET(paths.cancel, options),
        signal,
      )) ?? null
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
  async function advance(command: Command) {
    const queryKey = keys.flow;
    await client.cancelQueries({ queryKey });
    try {
      const result = await submitFlow(command);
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
