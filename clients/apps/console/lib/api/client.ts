import { createApiClient } from "@kegryn/api";
import {
  type QueryFunction,
  type QueryKey,
  queryOptions,
} from "@tanstack/react-query";
import createQueryClient from "openapi-react-query";
import { z } from "zod";
import { ApiError } from "./error";
import type { RequestOptions } from "./types";

const defaults = {
  cache: "no-store",
  credentials: "same-origin",
  redirect: "error",
} as const;

const api = createApiClient({
  ...defaults,
  headers: { Accept: "application/json" },
  fetch: (input) => fetch(input),
});

// Generated React Query functions throw the response body on HTTP errors.
// Normalize failures first so status, retry metadata and request IDs survive.
api.use({
  async onResponse({ response }) {
    if (response.ok) return;
    const value = await response.json().catch(() => undefined);
    throw ApiError.from(response, value);
  },
});

export const queries = createQueryClient(api);
export function contract<T>(
  schema: z.ZodType<T>,
  call: (
    api: ReturnType<typeof createApiClient>,
    options: { baseUrl: string; signal: AbortSignal },
  ) => Promise<{ response: Response; data?: unknown; error?: unknown }>,
  signal?: AbortSignal,
  expectedStatus?: number,
) {
  return send(signal, async (combined) => {
    const { data, response } = await call(api, {
      baseUrl: `${location.origin}/api`,
      signal: combined,
    });
    if (expectedStatus !== undefined && response.status !== expectedStatus)
      throw invalidResponse(response);
    if (data === undefined && response.status !== 204 && expectedStatus !== 202)
      throw invalidResponse(response);
    const parsed = schema.safeParse(data);
    if (!parsed.success) throw invalidResponse(response);
    return parsed.data;
  });
}

export type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

export async function request<T>(
  method: Method,
  path: `/${string}`,
  schema: z.ZodType<T>,
  {
    signal,
    query,
    organizationId,
    idempotencyKey,
    body,
  }: RequestOptions & { body?: unknown } = {},
): Promise<T> {
  if (!/^\/[a-zA-Z0-9_/-]+$/.test(path) || path.includes("//")) {
    throw new TypeError("Expected an API resource path");
  }
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query ?? {})) {
    if (value !== undefined) params.set(key, String(value));
  }
  const headers = new Headers({ Accept: "application/json" });
  if (body !== undefined) headers.set("Content-Type", "application/json");
  if (organizationId) headers.set("X-Organization-ID", organizationId);
  if (idempotencyKey) headers.set("Idempotency-Key", idempotencyKey);
  const url = `/api/v1${path}${params.size ? `?${params}` : ""}`;
  const payload = JSON.stringify(body);
  const { response, text } = await send(signal, async (combined) => {
    const response = await fetch(url, {
      ...defaults,
      method,
      headers,
      body: payload,
      signal: combined,
    });
    return { response, text: await response.text() };
  });

  let value: unknown;
  if (text) {
    try {
      value = JSON.parse(text);
    } catch {
      if (!response.ok) throw ApiError.from(response, undefined);
      throw invalidResponse(response);
    }
  }
  if (!response.ok) throw ApiError.from(response, value);
  if (response.status !== 204 && !text) throw invalidResponse(response);
  const parsed = schema.safeParse(value);
  if (!parsed.success) throw invalidResponse(response);
  return parsed.data;
}

async function send<T>(
  signal: AbortSignal | undefined,
  run: (signal: AbortSignal) => Promise<T>,
): Promise<T> {
  // Bound connection setup without aborting a stream after headers arrive.
  const controller = new AbortController();
  const timeout = controller.signal;
  const timer = setTimeout(() => controller.abort(), 15000);
  try {
    return await run(signal ? AbortSignal.any([signal, timeout]) : timeout);
  } catch (error) {
    if (signal?.aborted || error instanceof ApiError) throw error;
    if (timeout.aborted)
      throw new ApiError(0, "TIMEOUT", "The request timed out.");
    if (error instanceof SyntaxError)
      throw new ApiError(
        200,
        "INVALID_RESPONSE",
        "Unexpected server response.",
      );
    throw new ApiError(0, "NETWORK", "Unable to reach Kegryn.");
  } finally {
    clearTimeout(timer);
  }
}

export function stream(
  call: (
    client: typeof api,
    options: { baseUrl: string; signal: AbortSignal; parseAs: "stream" },
  ) => Promise<{ response: Response }>,
  signal?: AbortSignal,
) {
  return send(signal, async (combined) => {
    const { response } = await call(api, {
      baseUrl: baseUrl(),
      signal: combined,
      parseAs: "stream",
    });
    const type = response.headers
      .get("Content-Type")
      ?.split(";")[0]
      ?.trim()
      .toLowerCase();
    if (
      response.status !== 200 ||
      !response.body ||
      !(type?.startsWith("audio/") || type === "application/octet-stream")
    ) {
      await response.body?.cancel();
      throw invalidResponse(response);
    }
    return response;
  });
}

function invalidResponse(response: Response) {
  return new ApiError(
    response.status,
    "INVALID_RESPONSE",
    "Unexpected server response.",
    response.headers.get("X-Request-ID") ?? undefined,
  );
}

export const pagination = z.object({
  limit: z.number(),
  offset: z.number(),
  has_more: z.boolean(),
});
export function success<T extends z.ZodType>(data: T) {
  return z.object({ success: z.literal(true), data });
}

// Keep session and organization prefixes for logout and tenant switches.
// The generated query function reads its HTTP method and URL from its own key.
export function scopedQuery<K extends QueryKey, T, U>(
  prefix: QueryKey,
  generated: { queryKey: K; queryFn: QueryFunction<T, K> },
  schema: z.ZodType<U>,
) {
  return queryOptions({
    queryKey: [...prefix, ...generated.queryKey],
    queryFn: (ctx) =>
      send(ctx.signal, async (signal) => {
        const result = await generated.queryFn({
          ...ctx,
          queryKey: generated.queryKey,
          signal,
        });
        const parsed = schema.safeParse(result);
        if (!parsed.success)
          throw new ApiError(
            200,
            "INVALID_RESPONSE",
            "Unexpected server response.",
          );
        return parsed.data;
      }),
  });
}

export function baseUrl() {
  return typeof location === "undefined" ? "/api" : `${location.origin}/api`;
}
