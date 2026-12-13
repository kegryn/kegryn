import "server-only";

import { randomUUID } from "node:crypto";
import { type NextRequest, NextResponse } from "next/server";

import { env } from "@/env";
import { createIdentityAssertion } from "@/server/identity";
import { getSession } from "@/server/session";

const ALLOWED_ROUTE_GROUPS = new Set([
  "organizations",
  "actions",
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
  "storage",
  "trunks",
  "webrtc",
]);

const ALLOWED_METHODS = new Set(["GET", "POST", "PUT", "PATCH", "DELETE"]);

const SAFE_METHODS = new Set(["GET", "HEAD"]);
const REQUEST_TIMEOUT_MS = 15_000;
const MAX_REQUEST_SIZE_BYTES = 10 * 1024 * 1024;
const TRUSTED_ORIGIN = new URL(env.BETTER_AUTH_URL).origin;

type RouteContext = {
  params: Promise<{
    path: string[];
  }>;
};

class RequestBodyTooLargeError extends Error {
  constructor() {
    super("Request body is too large.");
    this.name = "RequestBodyTooLargeError";
  }
}

function jsonError(message: string, status: number) {
  return NextResponse.json(
    {
      error: {
        message,
      },
    },
    { status },
  );
}

function getValidatedPath(path: string[], method: string): string | null {
  const actionPath =
    (path[0] === "agents" &&
      ((path.length === 1 && method === "GET") ||
        (path[2] === "actions" && (path.length === 3 || path.length === 4)))) ||
    (path.length === 5 &&
      path[0] === "sessions" &&
      path[2] === "actions" &&
      path[4] === "simulate");
  if (
    path.length === 0 ||
    (!actionPath && !ALLOWED_ROUTE_GROUPS.has(path[0]))
  ) {
    return null;
  }

  for (const segment of path) {
    if (
      !segment ||
      segment === "." ||
      segment === ".." ||
      segment.includes("/") ||
      segment.includes("\\") ||
      segment.includes("%") ||
      segment.split("").some((character) => {
        const code = character.charCodeAt(0);
        return code <= 0x1f || code === 0x7f;
      })
    ) {
      return null;
    }
  }

  return path.map((segment) => encodeURIComponent(segment)).join("/");
}

function buildBackendURL(request: NextRequest, path: string): URL {
  const upstreamURL = new URL(`/v1/${path}`, env.BACKEND_URL);
  upstreamURL.search = request.nextUrl.search;

  return upstreamURL;
}

function validateBrowserRequest(request: NextRequest): boolean {
  const fetchSite = request.headers.get("sec-fetch-site");

  if (fetchSite === "cross-site") {
    return false;
  }

  if (SAFE_METHODS.has(request.method)) {
    return true;
  }

  const origin = request.headers.get("origin");

  if (!origin) {
    return false;
  }

  try {
    return new URL(origin).origin === TRUSTED_ORIGIN;
  } catch {
    return false;
  }
}

async function readRequestBody(
  request: NextRequest,
): Promise<Uint8Array<ArrayBuffer> | undefined> {
  if (!request.body) {
    return undefined;
  }

  const reader = request.body.getReader();
  const chunks: Uint8Array[] = [];
  let totalSize = 0;

  while (true) {
    const { done, value } = await reader.read();

    if (done) {
      break;
    }

    totalSize += value.byteLength;

    if (totalSize > MAX_REQUEST_SIZE_BYTES) {
      await reader.cancel();
      throw new RequestBodyTooLargeError();
    }

    chunks.push(value);
  }

  const body = new Uint8Array(totalSize);
  let offset = 0;

  for (const chunk of chunks) {
    body.set(chunk, offset);
    offset += chunk.byteLength;
  }

  return body;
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
    "prefer",
    "x-organization-id",
  ]) {
    const value = request.headers.get(name);

    if (value) {
      headers.set(name, value);
    }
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
    "content-disposition",
    "etag",
    "last-modified",
    "retry-after",
    "x-content-type-options",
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
  context: RouteContext,
): Promise<Response> {
  if (!ALLOWED_METHODS.has(request.method)) {
    return jsonError("Method not allowed.", 405);
  }

  if (!validateBrowserRequest(request)) {
    return jsonError("Forbidden request origin.", 403);
  }

  const { path } = await context.params;
  const validatedPath = getValidatedPath(path, request.method);

  if (!validatedPath) {
    return jsonError("API route is not available through the Console.", 404);
  }

  const contentLength = request.headers.get("content-length");

  if (contentLength !== null) {
    if (!/^(0|[1-9][0-9]*)$/.test(contentLength)) {
      return jsonError("Invalid Content-Length header.", 400);
    }

    if (Number(contentLength) > MAX_REQUEST_SIZE_BYTES) {
      return jsonError("Request body is too large.", 413);
    }
  }

  try {
    const session = await getSession();

    if (!session) {
      return jsonError("Unauthenticated.", 401);
    }

    const assertion = createIdentityAssertion(
      session.user.id,
      session.session.id,
      session.user.email,
      session.user.name,
    );
    const upstreamURL = buildBackendURL(request, validatedPath);
    const hasBody = !SAFE_METHODS.has(request.method);
    const body = hasBody ? await readRequestBody(request) : undefined;

    const upstream = await fetch(upstreamURL, {
      method: request.method,
      headers: getForwardedHeaders(request, assertion),
      body,
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
    });

    return new Response(upstream.body, {
      status: upstream.status,
      headers: getResponseHeaders(upstream),
    });
  } catch (error) {
    if (error instanceof RequestBodyTooLargeError) {
      return jsonError("Request body is too large.", 413);
    }

    if (error instanceof Error && error.name === "TimeoutError") {
      return jsonError("The backend request timed out.", 504);
    }

    return jsonError("The backend request failed.", 502);
  }
}
