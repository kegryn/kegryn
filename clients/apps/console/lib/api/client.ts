import { type components, createApiClient } from "@kegryn/api";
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

const organizations = z.object({
  success: z.literal(true),
  data: z.array(
    z.object({
      id: z.uuid(),
      name: z.string(),
      email: z.string(),
      role: z.string(),
      status: z.string(),
      created_at: z.iso.datetime({ offset: true }),
      updated_at: z.iso.datetime({ offset: true }),
    }),
  ),
}) satisfies z.ZodType<components["schemas"]["SuccessListOrganization"]>;

export function contract<T>(
  schema: z.ZodType<T>,
  call: (
    api: ReturnType<typeof createApiClient>,
    options: { baseUrl: string; signal: AbortSignal },
  ) => Promise<{ response: Response; data?: unknown; error?: unknown }>,
  signal?: AbortSignal,
) {
  return send(signal, async (combined) => {
    const { data, error, response } = await call(api, {
      baseUrl: `${location.origin}/api`,
      signal: combined,
    });
    if (!response.ok) throw ApiError.from(response, error);
    if (response.status !== 204 && data === undefined)
      throw invalidResponse(response);
    const parsed = schema.safeParse(data);
    if (!parsed.success) throw invalidResponse(response);
    return parsed.data;
  });
}

export async function listOrganizations(signal: AbortSignal) {
  const result = await contract(
    organizations,
    (api, options) => api.GET("/v1/organizations", options),
    signal,
  );
  return result.data;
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
  const timeout = AbortSignal.timeout(15000);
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
  }
}

function invalidResponse(response: Response) {
  return new ApiError(
    response.status,
    "INVALID_RESPONSE",
    "Unexpected server response.",
    response.headers.get("X-Request-ID") ?? undefined,
  );
}
