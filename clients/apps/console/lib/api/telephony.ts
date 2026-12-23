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
function scope(org: string) {
  const header = { "X-Organization-ID": uuid.parse(org) };
  const callResponse = z.strictObject({
    answered_at: timestamp.optional(),
    created_at: timestamp,
    direction: z.string(),
    ended_at: timestamp.optional(),
    from_uri: z.string(),
    hangup_reason: z.string().optional(),
    id: uuid,
    media_state: z.string(),
    organization_id: z.literal(org),
    sip_call_id: z.string().optional(),
    started_at: timestamp.optional(),
    state: z.string(),
    to_uri: z.string(),
    trunk_endpoint_id: uuid.optional(),
    trunk_id: uuid.optional(),
    updated_at: timestamp,
  }) satisfies z.ZodType<Schema["CallResponse"]>;
  const numberResponse = z.strictObject({
    country_code: z.string(),
    created_at: timestamp,
    id: uuid,
    number: z.string(),
    organization_id: z.literal(org),
    status: z.string(),
    trunk_id: uuid.optional(),
    updated_at: timestamp,
    voice_enabled: z.boolean(),
  }) satisfies z.ZodType<Schema["NumberResponse"]>;
  const trunkResponse = z.strictObject({
    codecs: z.array(z.string()).nullable(),
    created_at: timestamp,
    direction: z.string(),
    has_inbound_credentials: z.boolean(),
    has_outbound_credentials: z.boolean(),
    id: uuid,
    inbound_auth_method: z.string(),
    inbound_enabled: z.boolean(),
    inbound_realm: z.string().optional(),
    inbound_username: z.string().optional(),
    max_concurrent_calls: z.int(),
    max_cps: z.int(),
    name: z.string(),
    organization_id: z.literal(org),
    outbound_auth_method: z.string(),
    outbound_realm: z.string().optional(),
    outbound_username: z.string().optional(),
    status: z.string(),
    supports_fax: z.boolean(),
    supports_video: z.boolean(),
    updated_at: timestamp,
  }) satisfies z.ZodType<Schema["TrunkResponse"]>;
  const endpointResponse = z.strictObject({
    consecutive_failures: z.int(),
    cooldown_until: timestamp.optional(),
    created_at: timestamp,
    direction: z.string(),
    enabled: z.boolean(),
    health_status: z.string(),
    host: z.string(),
    id: uuid,
    last_checked_at: timestamp.optional(),
    last_error: z.string().optional(),
    last_latency_ms: z.int().optional(),
    last_response_code: z.int().optional(),
    organization_id: z.literal(org),
    port: z.int(),
    priority: z.int(),
    transport: z.string(),
    trunk_id: uuid,
    updated_at: timestamp,
    weight: z.int(),
  }) satisfies z.ZodType<Schema["EndpointResponse"]>;
  const sourceIPResponse = z.strictObject({
    cidr: z.string(),
    created_at: timestamp,
    id: uuid,
    trunk_id: uuid,
  }) satisfies z.ZodType<Schema["SourceIPResponse"]>;
  const sourceIPList = z.strictObject({
    source_ips: z.array(sourceIPResponse).nullable(),
  }) satisfies z.ZodType<Schema["SourceIPList"]>;
  const endpointList = z.strictObject({
    endpoints: z.array(endpointResponse).nullable(),
  }) satisfies z.ZodType<Schema["EndpointList"]>;
  const agentBinding = z.strictObject({
    agent_id: uuid,
    organization_id: z.literal(org),
    phone_number_id: uuid,
  }) satisfies z.ZodType<Schema["AgentBinding"]>;
  const hangupResult = z.strictObject({
    message: z.string(),
  }) satisfies z.ZodType<Schema["HangupResult"]>;
  const validationResponse = z.strictObject({
    errors: z.array(z.string()).nullable(),
    valid: z.boolean(),
    warnings: z.array(z.string()).nullable(),
  }) satisfies z.ZodType<Schema["ValidationResponse"]>;
  return {
    header,
    callResponse,
    numberResponse,
    trunkResponse,
    endpointResponse,
    sourceIPResponse,
    sourceIPList,
    endpointList,
    agentBinding,
    hangupResult,
    validationResponse,
  };
}
export function telephonyQueries(session: string, org: string) {
  const prefix = keys.telephony(session, org);
  const base = baseUrl();
  const models = scope(org);
  const { header } = models;
  return {
    listCalls: (query?: operations["listCalls"]["parameters"]["query"]) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/calls", {
          baseUrl: base,
          params: { header, query },
        }),
        success(z.array(models.callResponse)).extend({ pagination }),
      ),
    getCall: (id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/calls/{id}", {
          baseUrl: base,
          params: { header, path: { id: uuid.parse(id) } },
        }),
        success(models.callResponse),
      ),
    listNumbers: (query?: operations["listNumbers"]["parameters"]["query"]) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/numbers", {
          baseUrl: base,
          params: { header, query },
        }),
        success(z.array(models.numberResponse)).extend({ pagination }),
      ),
    getNumber: (number_id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/numbers/{number_id}", {
          baseUrl: base,
          params: { header, path: { number_id: uuid.parse(number_id) } },
        }),
        success(models.numberResponse),
      ),
    getNumberAgent: (number_id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/numbers/{number_id}/agent", {
          baseUrl: base,
          params: { header, path: { number_id: uuid.parse(number_id) } },
        }),
        success(models.agentBinding),
      ),
    listTrunks: (query?: operations["listTrunks"]["parameters"]["query"]) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/trunks", {
          baseUrl: base,
          params: { header, query },
        }),
        success(z.array(models.trunkResponse)).extend({ pagination }),
      ),
    getTrunk: (trunk_id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/trunks/{trunk_id}", {
          baseUrl: base,
          params: { header, path: { trunk_id: uuid.parse(trunk_id) } },
        }),
        success(models.trunkResponse),
      ),
    listSourceIPs: (trunk_id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/trunks/{trunk_id}/source-ips", {
          baseUrl: base,
          params: { header, path: { trunk_id: uuid.parse(trunk_id) } },
        }),
        success(models.sourceIPList),
      ),
    listEndpoints: (trunk_id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/trunks/{trunk_id}/endpoints", {
          baseUrl: base,
          params: { header, path: { trunk_id: uuid.parse(trunk_id) } },
        }),
        success(models.endpointList),
      ),
    getEndpoint: (trunk_id: string, endpoint_id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions(
          "get",
          "/v1/trunks/{trunk_id}/endpoints/{endpoint_id}",
          {
            baseUrl: base,
            params: {
              header,
              path: {
                trunk_id: uuid.parse(trunk_id),
                endpoint_id: uuid.parse(endpoint_id),
              },
            },
          },
        ),
        success(models.endpointResponse),
      ),
  };
}
// Writes bypass the mutation cache and automatic retries. Reuse the
// caller's key when retrying an ambiguous call or number operation.
export function telephonyActions(org: string, refresh: () => Promise<void>) {
  async function write<T>(
    schema: z.ZodType<T>,
    status: number,
    call: Parameters<typeof contract<T>>[1],
  ) {
    const result = await contract(schema, call, undefined, status);
    await refresh();
    return result;
  }
  const models = scope(org);
  const { header } = models;
  const keyed = (key: string) => ({
    ...header,
    "Idempotency-Key": z.string().trim().min(1).max(255).parse(key),
  });
  return {
    createCall: (body: Schema["CreateCall"], key: string) =>
      write(success(models.callResponse), 201, (api, o) =>
        api.POST("/v1/calls", {
          ...o,
          params: {
            header: keyed(key),
          },
          body,
        }),
      ),
    hangupCall: (id: string, key: string) =>
      write(success(models.hangupResult), 200, (api, o) =>
        api.POST("/v1/calls/{id}/hangup", {
          ...o,
          params: {
            header: keyed(key),
            path: { id: uuid.parse(id) },
          },
        }),
      ),
    createNumber: (body: Schema["CreateNumber"], key: string) =>
      write(success(models.numberResponse), 201, (api, o) =>
        api.POST("/v1/numbers", {
          ...o,
          params: {
            header: keyed(key),
          },
          body,
        }),
      ),
    updateNumber: (number_id: string, body: Schema["UpdateNumber"]) =>
      write(success(models.numberResponse), 200, (api, o) =>
        api.PATCH("/v1/numbers/{number_id}", {
          ...o,
          params: { header, path: { number_id: uuid.parse(number_id) } },
          body,
        }),
      ),
    deleteNumber: (number_id: string) =>
      write(z.undefined(), 204, (api, o) =>
        api.DELETE("/v1/numbers/{number_id}", {
          ...o,
          params: { header, path: { number_id: uuid.parse(number_id) } },
        }),
      ),
    setNumberTrunk: (number_id: string, body: Schema["SetTrunkRequest"]) =>
      write(success(models.numberResponse), 200, (api, o) =>
        api.PATCH("/v1/numbers/{number_id}/trunk", {
          ...o,
          params: { header, path: { number_id: uuid.parse(number_id) } },
          body,
        }),
      ),
    setNumberAgent: (number_id: string, body: Schema["SetAgentRequest"]) =>
      write(success(models.agentBinding), 200, (api, o) =>
        api.PUT("/v1/numbers/{number_id}/agent", {
          ...o,
          params: { header, path: { number_id: uuid.parse(number_id) } },
          body,
        }),
      ),
    removeNumberAgent: (number_id: string) =>
      write(z.undefined(), 204, (api, o) =>
        api.DELETE("/v1/numbers/{number_id}/agent", {
          ...o,
          params: { header, path: { number_id: uuid.parse(number_id) } },
        }),
      ),
    createTrunk: (body: Schema["CreateTrunk"]) =>
      write(success(models.trunkResponse), 201, (api, o) =>
        api.POST("/v1/trunks", { ...o, params: { header }, body }),
      ),
    updateTrunk: (trunk_id: string, body: Schema["UpdateTrunk"]) =>
      write(success(models.trunkResponse), 200, (api, o) =>
        api.PATCH("/v1/trunks/{trunk_id}", {
          ...o,
          params: { header, path: { trunk_id: uuid.parse(trunk_id) } },
          body,
        }),
      ),
    deleteTrunk: (trunk_id: string) =>
      write(z.undefined(), 204, (api, o) =>
        api.DELETE("/v1/trunks/{trunk_id}", {
          ...o,
          params: { header, path: { trunk_id: uuid.parse(trunk_id) } },
        }),
      ),
    validateTrunk: (trunk_id: string) =>
      write(success(models.validationResponse), 200, (api, o) =>
        api.POST("/v1/trunks/{trunk_id}/validate", {
          ...o,
          params: { header, path: { trunk_id: uuid.parse(trunk_id) } },
        }),
      ),
    setOutboundAuth: (trunk_id: string, body: Schema["AuthRequest"]) =>
      write(z.undefined(), 204, (api, o) =>
        api.PUT("/v1/trunks/{trunk_id}/outbound-auth", {
          ...o,
          params: { header, path: { trunk_id: uuid.parse(trunk_id) } },
          body,
        }),
      ),
    clearOutboundAuth: (trunk_id: string) =>
      write(z.undefined(), 204, (api, o) =>
        api.DELETE("/v1/trunks/{trunk_id}/outbound-auth", {
          ...o,
          params: { header, path: { trunk_id: uuid.parse(trunk_id) } },
        }),
      ),
    setInboundAuth: (trunk_id: string, body: Schema["AuthRequest"]) =>
      write(z.undefined(), 204, (api, o) =>
        api.PUT("/v1/trunks/{trunk_id}/inbound-auth", {
          ...o,
          params: { header, path: { trunk_id: uuid.parse(trunk_id) } },
          body,
        }),
      ),
    createSourceIP: (trunk_id: string, body: Schema["SourceIPRequest"]) =>
      write(success(models.sourceIPResponse), 201, (api, o) =>
        api.POST("/v1/trunks/{trunk_id}/source-ips", {
          ...o,
          params: { header, path: { trunk_id: uuid.parse(trunk_id) } },
          body,
        }),
      ),
    deleteSourceIP: (trunk_id: string, source_ip_id: string) =>
      write(z.undefined(), 204, (api, o) =>
        api.DELETE("/v1/trunks/{trunk_id}/source-ips/{source_ip_id}", {
          ...o,
          params: {
            header,
            path: {
              trunk_id: uuid.parse(trunk_id),
              source_ip_id: uuid.parse(source_ip_id),
            },
          },
        }),
      ),
    createEndpoint: (trunk_id: string, body: Schema["EndpointCreateRequest"]) =>
      write(success(models.endpointResponse), 201, (api, o) =>
        api.POST("/v1/trunks/{trunk_id}/endpoints", {
          ...o,
          params: { header, path: { trunk_id: uuid.parse(trunk_id) } },
          body,
        }),
      ),
    updateEndpoint: (
      trunk_id: string,
      endpoint_id: string,
      body: Schema["EndpointUpdateRequest"],
    ) =>
      write(success(models.endpointResponse), 200, (api, o) =>
        api.PATCH("/v1/trunks/{trunk_id}/endpoints/{endpoint_id}", {
          ...o,
          params: {
            header,
            path: {
              trunk_id: uuid.parse(trunk_id),
              endpoint_id: uuid.parse(endpoint_id),
            },
          },
          body,
        }),
      ),
    deleteEndpoint: (trunk_id: string, endpoint_id: string) =>
      write(z.undefined(), 204, (api, o) =>
        api.DELETE("/v1/trunks/{trunk_id}/endpoints/{endpoint_id}", {
          ...o,
          params: {
            header,
            path: {
              trunk_id: uuid.parse(trunk_id),
              endpoint_id: uuid.parse(endpoint_id),
            },
          },
        }),
      ),
  };
}
