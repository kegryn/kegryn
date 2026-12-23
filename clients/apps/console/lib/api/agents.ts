import type { components, operations } from "@kegryn/api";
import { z } from "zod";
import { keys } from "@/lib/query/keys";
import {
  baseUrl,
  contract,
  pagination,
  queries,
  scopedQuery,
  success,
} from "./client";

type Schema = components["schemas"];
const uuid = z.uuid();
const timestamp = z.iso.datetime({ offset: true });
const binding = z.strictObject({
  provider: z.string(),
  model: z.string(),
  credential_id: uuid,
});
const configuration = z.strictObject({
  stt: binding,
  llm: binding,
  tts: binding,
}) satisfies z.ZodType<Schema["ModelConfiguration"]>;
const provider = z.object({
  name: z.string(),
  roles: z.array(z.string()),
  credential_verification: z.boolean(),
  model_validation: z.boolean(),
}) satisfies z.ZodType<Schema["Provider"]>;
const credential = z.strictObject({
  id: uuid,
  provider: z.string(),
  name: z.string(),
  created_at: timestamp,
  verified_at: timestamp.nullable(),
}) satisfies z.ZodType<Schema["ProviderCredential"]>;
const listedCredential = credential.extend({
  revoked_at: timestamp.nullable(),
}) satisfies z.ZodType<Schema["ListedCredential"]>;
const tool = z.object({
  name: z.literal("call_status"),
  operation: z.literal("read"),
  enabled: z.boolean(),
  token_ttl_seconds: z.int().min(1).max(9).optional(),
}) satisfies z.ZodType<Schema["Permission"]>;

function agent(org: string) {
  return z.object({
    id: uuid,
    organization_id: z.literal(org),
    name: z.string(),
    instructions: z.string(),
    status: z.enum(["active", "disabled"]),
    created_at: timestamp,
    updated_at: timestamp,
    deleted_at: timestamp.nullable(),
    ready: z.boolean(),
    model_configuration: configuration.nullable(),
    allow_call_status: z.boolean(),
    call_status_tool_id: uuid.nullable(),
  }) satisfies z.ZodType<Schema["Agent"]>;
}

function scope(org: string) {
  const header = { "X-Organization-ID": uuid.parse(org) };
  return {
    header,
    agent: (id: string) => ({ header, path: { id: uuid.parse(id) } }),
    credential: (id: string) => ({
      header,
      path: { credential_id: uuid.parse(id) },
    }),
  };
}

export function agentQueries(session: string, org: string) {
  const prefix = keys.agents(session, org);
  const params = scope(org);
  const base = baseUrl();
  return {
    list: (query?: operations["listAgents"]["parameters"]["query"]) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/agents", {
          baseUrl: base,
          params: { header: params.header, query },
        }),
        success(z.array(agent(org))).extend({ pagination }),
      ),
    details: (id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/agents/{id}", {
          baseUrl: base,
          params: params.agent(id),
        }),
        success(agent(org)),
      ),
    tools: (id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/agents/{id}/tools", {
          baseUrl: base,
          params: params.agent(id),
        }),
        success(z.array(tool)),
      ),
    providers: (query?: operations["listProviders"]["parameters"]["query"]) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/providers", {
          baseUrl: base,
          params: { header: params.header, query },
        }),
        success(z.array(provider)).extend({ pagination }),
      ),
    credentials: (
      query?: operations["listProviderCredentials"]["parameters"]["query"],
    ) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/provider-credentials", {
          baseUrl: base,
          params: { header: params.header, query },
        }),
        success(z.array(listedCredential)).extend({ pagination }),
      ),
  };
}

// Keep keys out of React Query mutation variables, caches and automatic retries.
export function agentActions(org: string, refresh: () => Promise<void>) {
  const params = scope(org);
  const headers = { header: params.header };
  async function write<T>(
    schema: z.ZodType<T>,
    status: number,
    call: Parameters<typeof contract<T>>[1],
  ) {
    const result = await contract(schema, call, undefined, status);
    await refresh();
    return result;
  }
  return {
    create: (body: Schema["CreateAgent"]) =>
      write(success(agent(org)), 201, (api, o) =>
        api.POST("/v1/agents", { ...o, params: headers, body }),
      ),
    update: (id: string, body: Schema["SaveRequest"]) =>
      write(success(agent(org)), 200, (api, o) =>
        api.PATCH("/v1/agents/{id}", { ...o, params: params.agent(id), body }),
      ),
    archive: (id: string) =>
      write(z.undefined(), 204, (api, o) =>
        api.DELETE("/v1/agents/{id}", { ...o, params: params.agent(id) }),
      ),
    setTool: (
      id: string,
      name: Schema["Permission"]["name"],
      body: Schema["SetPermissionRequest"],
    ) =>
      write(z.undefined(), 204, (api, o) =>
        api.PUT("/v1/agents/{id}/tools/{name}", {
          ...o,
          params: { ...headers, path: { id: uuid.parse(id), name } },
          body,
        }),
      ),
    verifyModels: async (body: Schema["ModelConfiguration"]) => {
      const models = configuration.parse(body);
      return contract(
        z.undefined(),
        (api, o) =>
          api.POST("/v1/providers/verify-models", {
            ...o,
            params: headers,
            body: models,
          }),
        undefined,
        204,
      );
    },
    createCredential: (body: Schema["CredentialRequest"]) =>
      write(success(credential), 201, (api, o) =>
        api.POST("/v1/provider-credentials", { ...o, params: headers, body }),
      ),
    verifyCredential: async (id: string) => {
      // A rejected existing key can invalidate the binding even on an error response.
      try {
        await contract(
          z.undefined(),
          (api, o) =>
            api.POST("/v1/provider-credentials/{credential_id}/verify", {
              ...o,
              params: params.credential(id),
            }),
          undefined,
          204,
        );
      } finally {
        await refresh();
      }
    },
    rotateCredential: (id: string, body: Schema["RotationRequest"]) =>
      write(z.undefined(), 204, (api, o) =>
        api.POST("/v1/provider-credentials/{credential_id}/rotate", {
          ...o,
          params: params.credential(id),
          body,
        }),
      ),
    revokeCredential: (id: string) =>
      write(z.undefined(), 204, (api, o) =>
        api.DELETE("/v1/provider-credentials/{credential_id}", {
          ...o,
          params: params.credential(id),
        }),
      ),
  };
}
