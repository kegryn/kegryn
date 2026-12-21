import type { z } from "zod";
import { ApiError } from "./error";
import type { RequestOptions } from "./types";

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
  const timeout = AbortSignal.timeout(15000);
  const url = `/api/v1${path}${params.size ? `?${params}` : ""}`;
  const payload = JSON.stringify(body);
  let response: Response;
  let text: string;
  try {
    response = await fetch(url, {
      method,
      headers,
      body: payload,
      cache: "no-store",
      credentials: "same-origin",
      redirect: "error",
      signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
    });
    text = await response.text();
  } catch (error) {
    if (signal?.aborted) throw error;
    if (timeout.aborted)
      throw new ApiError(0, "TIMEOUT", "The request timed out.");
    throw new ApiError(0, "NETWORK", "Unable to reach Kegryn.");
  }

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

function invalidResponse(response: Response) {
  return new ApiError(
    response.status,
    "INVALID_RESPONSE",
    "Unexpected server response.",
    response.headers.get("X-Request-ID") ?? undefined,
  );
}
