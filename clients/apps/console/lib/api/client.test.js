import { afterEach, beforeEach, expect, test } from "bun:test";
import { z } from "zod";
import { submitFlow } from "@/lib/auth/flow";
import {
  currentSession,
  listSessions,
  revokeSession,
} from "@/lib/auth/session";
import { listOrganizations, request } from "./client";

const original = globalThis.fetch;
const previous = globalThis.location;
beforeEach(() => {
  globalThis.location = new URL("https://console.example.test");
});
afterEach(() => {
  globalThis.location = previous;
  globalThis.fetch = original;
});

test("only unauthorized current sessions resolve to anonymous", async () => {
  const signal = new AbortController().signal;
  globalThis.fetch = async () => new Response(null, { status: 401 });
  expect(await currentSession(signal)).toBeNull();
  globalThis.fetch = async () => new Response("proxy failure", { status: 503 });
  await expect(currentSession(signal)).rejects.toMatchObject({ status: 503 });
  globalThis.fetch = async () => Response.json({ success: true });
  await expect(currentSession(signal)).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
});

test("keeps pagination and forwards filters without adding an organization to session requests", async () => {
  const result = {
    success: true,
    data: [],
    pagination: { limit: 10, offset: 0, has_more: false },
  };
  globalThis.fetch = async (req) => {
    expect(req.url).toBe(
      "https://console.example.test/api/v1/auth/sessions?limit=10&offset=0&order=desc",
    );
    expect(req.headers.has("X-Organization-ID")).toBe(false);
    expect(req.cache).toBe("no-store");
    return Response.json(result);
  };
  expect(await listSessions({ limit: 10, offset: 0, order: "desc" })).toEqual(
    result,
  );
});

test("handles empty revocation responses and rejects invalid session paths", async () => {
  const calls = [];
  globalThis.fetch = async (req) => {
    calls.push([req.method, new URL(req.url).pathname]);
    return new Response(null, { status: 204 });
  };
  await revokeSession("current");
  await revokeSession("all");
  expect(() => revokeSession("../users")).toThrow();
  expect(calls).toEqual([
    ["DELETE", "/api/v1/auth/sessions/current"],
    ["DELETE", "/api/v1/auth/sessions"],
  ]);
});

test("preserves retry and request metadata without exposing upstream errors", async () => {
  globalThis.fetch = async () =>
    Response.json(
      { error: { code: "TEMPORARY", message: "private diagnostic" } },
      {
        status: 503,
        headers: { "Retry-After": "12", "X-Request-ID": "test-id" },
      },
    );
  await expect(request("GET", "/users/me", z.unknown())).rejects.toMatchObject({
    requestId: "test-id",
    retryAfterMs: 12000,
    code: "TEMPORARY",
    message: "The service is temporarily unavailable.",
  });
});

test("a failed OTP delivery can still advance the flow version", async () => {
  const flow = { state: "email_verification", version: 7 };
  globalThis.fetch = async () =>
    Response.json({ error: "delivery_failed", flow }, { status: 500 });
  await expect(submitFlow({ action: "otp", version: 6 })).rejects.toMatchObject(
    { code: "delivery_failed", flow },
  );
});

test("generated organization requests preserve browser session and validate responses", async () => {
  const signal = new AbortController().signal;
  globalThis.fetch = async (req) => {
    expect(req.url).toBe("https://console.example.test/api/v1/organizations");
    expect(req.cache).toBe("no-store");
    return Response.json({ success: true, data: [] });
  };
  expect(await listOrganizations(signal)).toEqual([]);
  globalThis.fetch = async () => Response.json({ success: true, data: [{}] });
  await expect(listOrganizations(signal)).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
});

test("flow cancellation sends the version in the DELETE body", async () => {
  globalThis.fetch = async (req) => {
    expect(req.method).toBe("DELETE");
    expect(new URL(req.url).pathname).toBe("/api/v1/auth/flows/current");
    expect(await req.json()).toEqual({ version: 2 });
    return Response.json({ state: "cancelled", version: 3 });
  };
  expect(await submitFlow({ action: "cancel", version: 2 })).toEqual({
    state: "cancelled",
    version: 3,
  });
});

test("flow proofs stay in the request body and stale versions surface as conflicts", async () => {
  globalThis.fetch = async (req) => {
    expect(req.url).toBe(
      "https://console.example.test/api/v1/auth/challenges/verify",
    );
    expect(await req.json()).toEqual({ version: 3, code: "012345" });
    return new Response(null, { status: 409 });
  };
  await expect(
    submitFlow({ action: "verify", version: 3, code: "012345" }),
  ).rejects.toMatchObject({ status: 409 });
});
