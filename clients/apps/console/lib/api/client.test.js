import { afterEach, beforeEach, expect, test } from "bun:test";
import { QueryClient } from "@tanstack/react-query";
import { z } from "zod";
import { submitFlow } from "@/lib/auth/flow";
import {
  currentSession,
  listSessions,
  revokeSession,
} from "@/lib/auth/session";
import { agentActions, agentQueries } from "./agents";
import { billingActions, billingQueries } from "./billing";
import { request } from "./client";
import { mediaActions, mediaQueries } from "./media";
import { platformActions, platformQueries } from "./platform";
import { telephonyActions, telephonyQueries } from "./telephony";
import {
  acceptInvitation,
  organizationActions,
  organizationList,
  organizationQueries,
} from "./tenancy";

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
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  globalThis.fetch = async (req) => {
    expect(req.url).toBe("https://console.example.test/api/v1/organizations");
    expect(req.cache).toBe("no-store");
    return Response.json({ success: true, data: [] });
  };
  expect((await client.fetchQuery(organizationList("user"))).data).toEqual([]);
  globalThis.fetch = async () => Response.json({ success: true, data: [{}] });
  await expect(
    client.fetchQuery(organizationList("another")),
  ).rejects.toMatchObject({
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

test("membership queries isolate sessions, organizations and filters", async () => {
  const id = crypto.randomUUID();
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  });
  const requests = [];
  globalThis.fetch = async (req) => {
    const url = new URL(req.url);
    const org = req.headers.get("X-Organization-ID");
    expect(url.pathname).toBe(`/api/v1/organizations/${org}/members`);
    requests.push([org, url.searchParams.get("role")]);
    return Response.json({
      success: true,
      data: [],
      pagination: { limit: 10, offset: 0, has_more: false },
    });
  };
  const other = crypto.randomUUID();
  for (const [session, org, role] of [
    ["first", id, "admin"],
    ["first", id, "admin"],
    ["first", id, "owner"],
    ["first", other, "admin"],
    ["second", id, "admin"],
  ]) {
    await client.fetchQuery(
      organizationQueries(session, org).members({ role }),
    );
  }
  expect(requests).toEqual([
    [id, "admin"],
    [id, "owner"],
    [other, "admin"],
    [id, "admin"],
  ]);
});

test("ownership transfers carry matching scope and preserve permission failures", async () => {
  const org = crypto.randomUUID();
  const user_id = crypto.randomUUID();
  globalThis.fetch = async (req) => {
    expect(req.headers.get("X-Organization-ID")).toBe(org);
    expect(new URL(req.url).pathname).toBe(
      `/api/v1/organizations/${org}/transfer`,
    );
    expect(await req.json()).toEqual({ user_id });
    return Response.json(
      {
        error: { code: "FORBIDDEN", message: "recent authentication required" },
      },
      { status: 403 },
    );
  };
  await expect(
    organizationActions(org, async () => {
      throw new Error("Unexpected refresh");
    }).transfer({ user_id }),
  ).rejects.toMatchObject({ status: 403, code: "FORBIDDEN" });
});

test("invitation acceptance only sends the token in the body", async () => {
  globalThis.fetch = async (req) => {
    expect(req.url).toBe(
      "https://console.example.test/api/v1/invitations/accept",
    );
    expect(req.headers.has("X-Organization-ID")).toBe(false);
    expect(await req.json()).toEqual({ token: "fixture" });
    return new Response(null, { status: 204 });
  };
  await acceptInvitation("fixture");
});

test("billing queries isolate nullable subscriptions by session and organization", async () => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  });
  const id = crypto.randomUUID();
  const other = crypto.randomUUID();
  const scopes = [];
  globalThis.fetch = async (req) => {
    scopes.push(req.headers.get("X-Organization-ID"));
    return Response.json({ success: true, data: { subscription: null } });
  };
  for (const [session, org] of [
    ["first", id],
    ["first", id],
    ["second", id],
    ["first", other],
  ]) {
    const result = await client.fetchQuery(
      billingQueries(session, org).subscription(),
    );
    expect(result.data.subscription).toBeNull();
  }
  expect(scopes).toEqual([id, id, other]);
});

test("concurrency writes refresh on 202 and do not retry a payment conflict", async () => {
  const id = crypto.randomUUID();
  let refreshed = 0;
  let calls = 0;
  const actions = billingActions(id, async () => {
    refreshed++;
  });
  globalThis.fetch = async (req) => {
    expect(req.headers.get("X-Organization-ID")).toBe(id);
    expect(req.method).toBe("PUT");
    expect(new URL(req.url).pathname).toBe(
      "/api/v1/billing/subscription/concurrency",
    );
    expect(await req.json()).toEqual({ extra_lines: 0 });
    calls++;
    return new Response(null, { status: calls === 1 ? 202 : 409 });
  };
  await actions.setConcurrency({ extra_lines: 0 });
  await expect(
    actions.setConcurrency({ extra_lines: 0 }),
  ).rejects.toMatchObject({ status: 409 });
  expect(calls).toBe(2);
  expect(refreshed).toBe(1);
});

test("top-up retries preserve the request ID and checkout links require HTTPS", async () => {
  const actions = billingActions(crypto.randomUUID(), async () => {});
  const input = { request_id: crypto.randomUUID(), amount_usd: 10 };
  let calls = 0;
  globalThis.fetch = async (req) => {
    expect(await req.json()).toEqual(input);
    calls++;
    return Response.json(
      {
        success: true,
        data: {
          url: calls === 1 ? "http://example.org" : "https://example.org/pay",
        },
      },
      { status: 201 },
    );
  };
  await expect(actions.topUp(input)).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
  expect((await actions.topUp(input)).data.url).toBe("https://example.org/pay");
  expect(calls).toBe(2);
});

test("partial billing limits preserve zero and omit unchanged settings", async () => {
  const actions = billingActions(crypto.randomUUID(), async () => {});
  globalThis.fetch = async (req) => {
    expect(req.method).toBe("PATCH");
    expect(await req.json()).toEqual({ daily_limit_micros: 0 });
    return new Response(null, { status: 204 });
  };
  await actions.updateLimits({ daily_limit_micros: 0 });
});

test("provider rotation keeps the key in the body and never retries a rejection", async () => {
  const org = crypto.randomUUID();
  const id = crypto.randomUUID();
  let calls = 0;
  let refreshed = 0;
  const actions = agentActions(org, async () => {
    refreshed++;
  });
  globalThis.fetch = async (req) => {
    calls++;
    expect(req.url).toBe(
      `https://console.example.test/api/v1/provider-credentials/${id}/rotate`,
    );
    expect(req.headers.get("X-Organization-ID")).toBe(org);
    expect(req.headers.has("Authorization")).toBe(false);
    expect(await req.json()).toEqual({ api_key: "fixture-value" });
    return new Response(null, { status: 400 });
  };
  await expect(
    actions.rotateCredential(id, { api_key: "fixture-value" }),
  ).rejects.toMatchObject({ status: 400 });
  expect(calls).toBe(1);
  expect(refreshed).toBe(0);
  globalThis.fetch = async () => new Response(null, { status: 400 });
  await expect(actions.verifyCredential(id)).rejects.toMatchObject({
    status: 400,
  });
  expect(refreshed).toBe(1);
});

test("credential reads reject unexpected secret fields before caching", async () => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const options = agentQueries("session", crypto.randomUUID()).credentials({
    provider: "fixture",
  });
  globalThis.fetch = async () =>
    Response.json({
      success: true,
      data: [
        {
          id: crypto.randomUUID(),
          name: "test",
          provider: "fixture",
          created_at: new Date().toISOString(),
          verified_at: null,
          revoked_at: null,
          api_key: "unexpected",
        },
      ],
      pagination: { limit: 10, offset: 0, has_more: false },
    });
  await expect(client.fetchQuery(options)).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
  expect(client.getQueryData(options.queryKey)).toBeUndefined();
});

test("model verification sends only customer-selected bindings and does not save", async () => {
  const actions = agentActions(crypto.randomUUID(), async () => {
    throw new Error("unexpected refresh");
  });
  const binding = {
    provider: "fixture",
    model: "customer-selection",
    credential_id: crypto.randomUUID(),
  };
  const cfg = { stt: binding, llm: binding, tts: binding };
  let calls = 0;
  globalThis.fetch = async (req) => {
    calls++;
    expect(new URL(req.url).pathname).toBe("/api/v1/providers/verify-models");
    expect(await req.json()).toEqual(cfg);
    return new Response(null, { status: 204 });
  };
  await actions.verifyModels(cfg);
  await expect(
    actions.verifyModels({ ...cfg, stt: { ...binding, api_key: "inline" } }),
  ).rejects.toThrow();
  expect(calls).toBe(1);
});

test("tool changes refresh the selected agent and accept an empty response", async () => {
  const id = crypto.randomUUID();
  let count = 0;
  const actions = agentActions(crypto.randomUUID(), async () => {
    count++;
  });
  globalThis.fetch = async (req) => {
    expect(req.method).toBe("PUT");
    expect(new URL(req.url).pathname).toBe(
      `/api/v1/agents/${id}/tools/call_status`,
    );
    expect(await req.json()).toEqual({ enabled: false });
    return new Response(null, { status: 204 });
  };
  await actions.setTool(id, "call_status", { enabled: false });
  expect(count).toBe(1);
});

test("outbound actions preserve caller keys without retrying failed dispatch", async () => {
  const org = crypto.randomUUID();
  const actions = telephonyActions(org, async () => {});
  const keys = [];
  globalThis.fetch = async (req) => {
    expect(req.headers.get("X-Organization-ID")).toBe(org);
    keys.push(req.headers.get("Idempotency-Key"));
    return new Response(null, { status: 503 });
  };
  const body = { from_uri: "sip:a@example.org", to_uri: "sip:b@example.org" };
  await expect(actions.createCall(body, "dispatch")).rejects.toMatchObject({
    status: 503,
  });
  await expect(
    actions.hangupCall(crypto.randomUUID(), "stop"),
  ).rejects.toMatchObject({ status: 503 });
  await expect(
    actions.createNumber(
      { number: "+12025550123", country_code: "US" },
      "line",
    ),
  ).rejects.toMatchObject({ status: 503 });
  expect(keys).toEqual(["dispatch", "stop", "line"]);
});

test("inbound agent assignments reject another tenant before caching", async () => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const number = crypto.randomUUID();
  const org = crypto.randomUUID();
  const options = telephonyQueries("session", org).getNumberAgent(number);
  globalThis.fetch = async (req) => {
    expect(req.url).toEndWith(`/v1/numbers/${number}/agent`);
    expect(req.headers.get("X-Organization-ID")).toBe(org);
    return Response.json({
      success: true,
      data: {
        phone_number_id: number,
        organization_id: crypto.randomUUID(),
        agent_id: crypto.randomUUID(),
      },
    });
  };
  await expect(client.fetchQuery(options)).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
  expect(client.getQueryData(options.queryKey)).toBeUndefined();
});

test("SIP credentials travel only in the request body and refresh after saving", async () => {
  let refreshed = 0;
  const actions = telephonyActions(crypto.randomUUID(), async () => {
    refreshed++;
  });
  const body = {
    method: "digest",
    username: "alice",
    realm: "example.org",
    secret: "fixture-secret",
  };
  globalThis.fetch = async (req) => {
    expect(req.url).not.toContain(body.secret);
    expect(JSON.stringify([...req.headers])).not.toContain(body.secret);
    expect(await req.json()).toEqual(body);
    return new Response(null, { status: 204 });
  };
  await actions.setInboundAuth(crypto.randomUUID(), body);
  await actions.setOutboundAuth(crypto.randomUUID(), body);
  expect(refreshed).toBe(2);
});

test("stale session stops refresh once without retrying another generation", async () => {
  let calls = 0;
  let refreshes = 0;
  const actions = mediaActions(crypto.randomUUID(), async () => {
    refreshes++;
  });
  globalThis.fetch = async (req) => {
    calls++;
    expect(await req.json()).toEqual({ generation: 3 });
    return new Response(null, { status: 409 });
  };
  await expect(
    actions.stopRuntimeSession(crypto.randomUUID(), { generation: 3 }),
  ).rejects.toMatchObject({ status: 409 });
  expect(calls).toBe(1);
  expect(refreshes).toBe(1);
});

test("playback rejects foreign URLs and active content, then streams authenticated audio", async () => {
  const id = crypto.randomUUID();
  const org = crypto.randomUUID();
  const actions = mediaActions(org, async () => {});
  globalThis.fetch = async () =>
    Response.json({
      success: true,
      data: { url: "https://example.org/audio" },
    });
  await expect(actions.getPlayback(id)).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
  globalThis.fetch = async () =>
    new Response("html", { headers: { "Content-Type": "text/html" } });
  await expect(actions.streamRecording(id)).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
  globalThis.fetch = async (req) => {
    expect(req.headers.get("X-Organization-ID")).toBe(org);
    expect(req.url).toEndWith(`/v1/recordings/${id}/playback/content`);
    return new Response(new Uint8Array([0, 255]), {
      headers: { "Content-Type": "audio/wav" },
    });
  };
  const response = await actions.streamRecording(id);
  expect(response.bodyUsed).toBe(false);
  expect(new Uint8Array(await response.arrayBuffer())).toEqual(
    new Uint8Array([0, 255]),
  );
});

test("recording queries reject cross-tenant data and deletion refreshes metadata", async () => {
  const org = crypto.randomUUID();
  const id = crypto.randomUUID();
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const options = mediaQueries("session", org).getRecording(id);
  const now = new Date().toISOString();
  globalThis.fetch = async () =>
    Response.json({
      success: true,
      data: {
        id,
        organization_id: crypto.randomUUID(),
        call_id: crypto.randomUUID(),
        created_at: now,
        updated_at: now,
        status: "completed",
      },
    });
  await expect(client.fetchQuery(options)).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
  expect(client.getQueryData(options.queryKey)).toBeUndefined();
  let refreshed = false;
  globalThis.fetch = async (req) => {
    expect(req.method).toBe("DELETE");
    return Response.json({
      success: true,
      data: { message: "recording deleted" },
    });
  };
  await mediaActions(org, async () => {
    refreshed = true;
  }).deleteRecording(id);
  expect(refreshed).toBe(true);
});

test("ICE requests bypass caching and include only the active organization", async () => {
  const org = crypto.randomUUID();
  const actions = mediaActions(org, async () => {});
  let count = 0;
  globalThis.fetch = async (req) => {
    expect(req.method).toBe("POST");
    expect(req.headers.get("X-Organization-ID")).toBe(org);
    expect(req.cache).toBe("no-store");
    return Response.json({
      success: true,
      data: {
        ice_servers: [
          {
            urls: ["turn:example.org"],
            username: "user",
            credential: String(++count),
          },
        ],
        expires_at: new Date(Date.now() + 60000).toISOString(),
      },
    });
  };
  await actions.issueICECredentials();
  await actions.issueICECredentials();
  expect(count).toBe(2);
});

test("credential reads match the organization path and reject one-time tokens", async () => {
  const org = crypto.randomUUID();
  const id = crypto.randomUUID();
  const now = new Date().toISOString();
  const credential = {
    ID: id,
    OrganizationID: org,
    CreatedBy: null,
    Name: "test",
    Description: null,
    TokenPrefix: "prefix",
    Scopes: [],
    LastUsedAt: null,
    LastUsedIP: "",
    ExpiresAt: null,
    DisabledAt: null,
    CreatedAt: now,
    UpdatedAt: now,
  };
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const options = platformQueries("session", org).getAPICredential(id);
  globalThis.fetch = async (req) => {
    expect(req.url).toEndWith(`/v1/organizations/${org}/credentials/${id}`);
    expect(req.headers.get("X-Organization-ID")).toBe(org);
    return Response.json({
      success: true,
      data: { ...credential, Token: "unexpected" },
    });
  };
  await expect(client.fetchQuery(options)).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
  expect(client.getQueryData(options.queryKey)).toBeUndefined();
  globalThis.fetch = async () =>
    Response.json({ success: true, data: credential });
  expect((await client.fetchQuery(options)).data.ID).toBe(id);
});

test("webhook rotation returns a signing secret only to the action caller", async () => {
  const org = crypto.randomUUID(),
    id = crypto.randomUUID(),
    now = new Date().toISOString();
  const webhook = {
    organization_id: org,
    id,
    created_at: now,
    updated_at: now,
    enabled: true,
    url: "https://example.org/hook",
    subscribed_events: ["call.created"],
    consecutive_failures: 0,
  };
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const options = platformQueries("session", org).getWebhook(id);
  globalThis.fetch = async (req) =>
    Response.json({
      success: true,
      data:
        req.method === "POST"
          ? { webhook, signing_secret: "fixture" }
          : { ...webhook, signing_secret: "unexpected" },
    });
  const result = await platformActions(org, async () => {}).rotateWebhookSecret(
    id,
  );
  expect(result.data.signing_secret).toBe("fixture");
  await expect(client.fetchQuery(options)).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
  expect(client.getQueryData(options.queryKey)).toBeUndefined();
});

test("storage rotation keeps keys in the body and never retries a failed request", async () => {
  const org = crypto.randomUUID(),
    id = crypto.randomUUID();
  const body = {
    access_key_id: "fixture-id",
    secret_access_key: "fixture-secret",
  };
  let calls = 0,
    refreshed = 0;
  globalThis.fetch = async (req) => {
    calls++;
    expect(req.url).toEndWith(`/v1/storage/${id}/credentials`);
    expect(JSON.stringify([...req.headers])).not.toContain("fixture");
    expect(await req.json()).toEqual(body);
    return new Response(null, { status: 503 });
  };
  await expect(
    platformActions(org, async () => {
      refreshed++;
    }).rotateStorageCredentials(id, body),
  ).rejects.toMatchObject({ status: 503 });
  expect(calls).toBe(1);
  expect(refreshed).toBe(0);
});

test("audit queries preserve filters and reject other tenants", async () => {
  const org = crypto.randomUUID();
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const options = platformQueries("session", org).listAuditEvents({
    actor_type: "user",
    action: "call.created",
  });
  globalThis.fetch = async (req) => {
    const params = new URL(req.url).searchParams;
    expect(params.get("actor_type")).toBe("user");
    expect(params.get("action")).toBe("call.created");
    return Response.json({
      success: true,
      data: [
        {
          id: crypto.randomUUID(),
          organization_id: crypto.randomUUID(),
          actor_id: crypto.randomUUID(),
          actor_type: "user",
          action: "call.created",
          target_id: crypto.randomUUID(),
          target_type: "call",
          metadata: {},
          occurred_at: new Date().toISOString(),
        },
      ],
      pagination: { limit: 20, offset: 0, has_more: false },
    });
  };
  await expect(client.fetchQuery(options)).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
});

test("retention updates preserve explicit false and refresh on success", async () => {
  const org = crypto.randomUUID(),
    now = new Date().toISOString();
  const body = { enabled: false, retention_days: 7 };
  let refreshed = false;
  globalThis.fetch = async (req) => {
    expect(req.url).toEndWith("/v1/retention-policies/recordings");
    expect(await req.json()).toEqual(body);
    return Response.json({
      success: true,
      data: {
        ...body,
        resource: "recordings",
        organization_id: org,
        created_at: now,
        updated_at: now,
      },
    });
  };
  await platformActions(org, async () => {
    refreshed = true;
  }).setRetentionPolicy("recordings", body);
  expect(refreshed).toBe(true);
});
