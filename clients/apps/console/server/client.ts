import "server-only";

import { randomUUID } from "node:crypto";
import { NextResponse, type NextRequest } from "next/server";

import { env } from "@/env";
import { createIdentityAssertion } from "@/server/identity";
import { getSession } from "@/server/session";

const ALLOWED_ROUTE_GROUPS = new Set([
  "users",
  "organizations",
  "invitations",
  "members",
  "credentials",
  "webhooks",
  "audit",
  "networking",
  "retention",
  "calls",
  "numbers",
  "recordings",
  "trunks",
  "webrtc"
]);

const ALLOWED_METHODS = new Set([
  "GET",
  "POST",
  "PUT",
  "PATCH",
  "DELETE"
]);

const REQUEST_TIMEOUT_MS = 15_000;
const MAX_REQUEST_SIZE_BYTES = 10 * 1024 * 1024;

type RouteContext = {
  params: Promise<{
    path: string[];
  }>;
};

function jsonError(message: string, status: number) {
  return NextResponse.json(
    {
      error: {
        message
      }
    },
    { status }
  );
}

function getValidatedPath(path: string[]): string | null {
  if (path.length === 0 || !ALLOWED_ROUTE_GROUPS.has(path[0])) {
    return null;
  }

  for (const segment of path) {
    if (
      !segment ||
      segment === "." ||
      segment === ".." ||
      segment.includes("/") ||
      segment.includes("\\") ||
      /[\u0000-\u001f\u007f]/.test(segment)
    ) {
      return null;
    }
  }

  return path.map((segment) => encodeURIComponent(segment)).join("/");
}

function getUpstreamURL(request: NextRequest, path: string): URL {
  if (!env.GO_API_URL) {
    throw new Error("Go API URL is not configured.");
  }

  const baseURL = new URL(env.GO_API_URL);

  if (baseURL.username || baseURL.password) {
    throw new Error("GO_API_URL must not contain credentials.");
  }

  if (process.env.NODE_ENV === "production" && baseURL.protocol !== "https:") {
    throw new Error("GO_API_URL must use HTTPS in production.");
  }

  const upstreamURL = new URL(baseURL);
  const basePath = baseURL.pathname.replace(/\/+$/, "");

  upstreamURL.pathname = `${basePath}/v1/${path}`;
  upstreamURL.search = request.nextUrl.search;
  upstreamURL.hash = "";

  return upstreamURL;
}

function validateBrowserOrigin(request: NextRequest): boolean {
  const origin = request.headers.get("origin");
  const safeMethod = request.method === "GET" || request.method === "HEAD";

  if (!origin) {
    return safeMethod;
  }

  try {
    return new URL(origin).origin === new URL(env.BETTER_AUTH_URL).origin;
  } catch {
    return false;
  }
}

function getForwardedHeaders(request: NextRequest, assertion: string): Headers {
  const headers = new Headers();

  for (const name of [
    "accept",
    "accept-language",
    "content-type",
    "if-match",
    "if-none-match",
    "idempotency-key",
    "prefer"
  ]) {
    const value = request.headers.get(name);

    if (value) {
      headers.set(name, value);
    }
  }

  const origin = request.headers.get("origin");

  if (origin) {
    headers.set("origin", origin);
  }

  headers.set("authorization", `Bearer ${assertion}`);
  headers.set("x-request-id", randomUUID());

  return headers;
}

function getResponseHeaders(upstream: Response): Headers {
  const headers = new Headers();

  for (const name of [
    "cache-control",
    "content-type",
    "etag",
    "last-modified",
    "retry-after"
  ]) {
    const value = upstream.headers.get(name);

    if (value) {
      headers.set(name, value);
    }
  }

  return headers;
}

export async function proxyRequest(
  request: NextRequest,
  context: RouteContext
): Promise<Response> {
  if (!ALLOWED_METHODS.has(request.method)) {
    return jsonError("Method not allowed.", 405);
  }

  if (!validateBrowserOrigin(request)) {
    return jsonError("Forbidden request origin.", 403);
  }

  const { path } = await context.params;
  const validatedPath = getValidatedPath(path);

  if (!validatedPath) {
    return jsonError("API route is not available through the Console.", 404);
  }

  const contentLength = Number(request.headers.get("content-length") ?? 0);

  if (contentLength > MAX_REQUEST_SIZE_BYTES) {
    return jsonError("Request body is too large.", 413);
  }

  try {
    const session = await getSession();

    if (!session) {
      return jsonError("Unauthenticated.", 401);
    }

    const assertion = createIdentityAssertion(session.user.id);
    const upstreamURL = getUpstreamURL(request, validatedPath);
    const hasBody = !["GET", "HEAD"].includes(request.method);

    const upstream = await fetch(upstreamURL, {
      method: request.method,
      headers: getForwardedHeaders(request, assertion),
      body: hasBody ? request.body : undefined,
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
      ...(hasBody ? { duplex: "half" as const } : {})
    });

    return new Response(upstream.body, {
      status: upstream.status,
      headers: getResponseHeaders(upstream)
    });
  } catch (error) {
    if (error instanceof Error && error.name === "TimeoutError") {
      return jsonError("The Go API request timed out.", 504);
    }

    return jsonError("The Go API request failed.", 502);
  }
}
