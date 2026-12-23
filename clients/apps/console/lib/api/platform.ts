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
type Resource =
  operations["setRetentionPolicy"]["parameters"]["path"]["resource"];
const uuid = z.uuid();
const timestamp = z.iso.datetime({ offset: true });
function scope(org: string) {
  const header = { "X-Organization-ID": uuid.parse(org) };
  const credential = z.strictObject({
    CreatedAt: timestamp,
    CreatedBy: uuid.nullable(),
    Description: z.string().nullable(),
    DisabledAt: timestamp.nullable(),
    ExpiresAt: timestamp.nullable(),
    ID: uuid,
    LastUsedAt: timestamp.nullable(),
    LastUsedIP: z.string(),
    Name: z.string(),
    OrganizationID: z.literal(org),
    Scopes: z.array(z.string()).nullable(),
    TokenPrefix: z.string(),
    UpdatedAt: timestamp,
  }) satisfies z.ZodType<Schema["Credential"]>;
  const createdCredential = z.strictObject({
    Credential: credential,
    Token: z.string().min(1),
  }) satisfies z.ZodType<Schema["CreatedCredential"]>;
  const webhookEndpoint = z.strictObject({
    consecutive_failures: z.int(),
    created_at: timestamp,
    disabled_at: timestamp.optional(),
    disabled_reason: z.string().optional(),
    enabled: z.boolean(),
    id: uuid,
    last_failure_at: timestamp.optional(),
    organization_id: z.literal(org),
    subscribed_events: z.array(z.string()).nullable(),
    updated_at: timestamp,
    url: z.string(),
  }) satisfies z.ZodType<Schema["WebhookEndpoint"]>;
  const webhookSecret = z.strictObject({
    signing_secret: z.string().min(1),
    webhook: webhookEndpoint,
  }) satisfies z.ZodType<Schema["WebhookSecret"]>;
  const webhookTest = z.strictObject({
    response_status: z.int(),
  }) satisfies z.ZodType<Schema["WebhookTest"]>;
  const deliveryResponse = z.strictObject({
    attempt_count: z.int(),
    created_at: timestamp,
    delivered_at: timestamp.optional(),
    endpoint_id: uuid,
    event_id: uuid,
    id: uuid,
    last_attempt_at: timestamp.optional(),
    last_error: z.string().optional(),
    last_replayed_at: timestamp.optional(),
    next_attempt_at: timestamp,
    replay_count: z.int(),
    response_body: z.string().optional(),
    response_status: z.int().optional(),
    status: z.string(),
    updated_at: timestamp,
  }) satisfies z.ZodType<Schema["DeliveryResponse"]>;
  const storageIntegration = z.strictObject({
    bucket: z.string(),
    created_at: timestamp,
    endpoint_url: z.string(),
    id: uuid,
    name: z.string(),
    object_prefix: z.string(),
    record_calls: z.boolean(),
    region: z.string(),
    status: z.string(),
    updated_at: timestamp,
    use_path_style: z.boolean(),
  }) satisfies z.ZodType<Schema["Integration"]>;
  const storageList = z.strictObject({
    storage_integrations: z.array(storageIntegration),
  }) satisfies z.ZodType<Schema["StorageList"]>;
  const auditEvent = z.strictObject({
    action: z.string(),
    actor_id: uuid,
    actor_type: z.string(),
    id: uuid,
    metadata: z.json(),
    occurred_at: timestamp,
    organization_id: z.literal(org),
    target_id: uuid,
    target_type: z.string(),
  }) satisfies z.ZodType<Schema["Event"]>;
  const retentionPolicy = z.strictObject({
    created_at: timestamp,
    enabled: z.boolean(),
    organization_id: z.literal(org),
    resource: z.enum(["recordings", "conversations", "audit_events"]),
    retention_days: z.int(),
    updated_at: timestamp,
  }) satisfies z.ZodType<Schema["Policy"]>;
  const retentionList = z.strictObject({
    retention_policies: z.array(retentionPolicy),
  }) satisfies z.ZodType<Schema["RetentionList"]>;
  return {
    header,
    credential,
    createdCredential,
    webhookEndpoint,
    webhookSecret,
    webhookTest,
    deliveryResponse,
    storageIntegration,
    storageList,
    auditEvent,
    retentionPolicy,
    retentionList,
  };
}
export function platformQueries(session: string, org: string) {
  const prefix = keys.platform(session, org);
  const base = baseUrl();
  const models = scope(org);
  const { header } = models;
  return {
    listAPICredentials: (
      query?: operations["listAPICredentials"]["parameters"]["query"],
    ) =>
      scopedQuery(
        prefix,
        queries.queryOptions(
          "get",
          "/v1/organizations/{organization_id}/credentials",
          {
            baseUrl: base,
            params: { header, path: { organization_id: org }, query },
          },
        ),
        success(z.array(models.credential)).extend({ pagination }),
      ),
    getAPICredential: (credential_id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions(
          "get",
          "/v1/organizations/{organization_id}/credentials/{credential_id}",
          {
            baseUrl: base,
            params: {
              header,
              path: {
                organization_id: org,
                credential_id: uuid.parse(credential_id),
              },
            },
          },
        ),
        success(models.credential.extend({ ID: z.literal(credential_id) })),
      ),
    listWebhooks: (query?: operations["listWebhooks"]["parameters"]["query"]) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/webhooks", {
          baseUrl: base,
          params: { header, query },
        }),
        success(z.array(models.webhookEndpoint)).extend({ pagination }),
      ),
    getWebhook: (webhook_id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/webhooks/{webhook_id}", {
          baseUrl: base,
          params: { header, path: { webhook_id: uuid.parse(webhook_id) } },
        }),
        success(models.webhookEndpoint.extend({ id: z.literal(webhook_id) })),
      ),
    listWebhookDeliveries: (
      webhook_id: string,
      query?: operations["listWebhookDeliveries"]["parameters"]["query"],
    ) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/webhooks/{webhook_id}/deliveries", {
          baseUrl: base,
          params: {
            header,
            path: { webhook_id: uuid.parse(webhook_id) },
            query,
          },
        }),
        success(
          z.array(
            models.deliveryResponse.extend({
              endpoint_id: z.literal(webhook_id),
            }),
          ),
        ).extend({ pagination }),
      ),
    getWebhookDelivery: (webhook_id: string, delivery_id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions(
          "get",
          "/v1/webhooks/{webhook_id}/deliveries/{delivery_id}",
          {
            baseUrl: base,
            params: {
              header,
              path: {
                webhook_id: uuid.parse(webhook_id),
                delivery_id: uuid.parse(delivery_id),
              },
            },
          },
        ),
        success(
          models.deliveryResponse.extend({
            endpoint_id: z.literal(webhook_id),
            id: z.literal(delivery_id),
          }),
        ),
      ),
    listStorageIntegrations: () =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/storage", {
          baseUrl: base,
          params: { header },
        }),
        success(models.storageList),
      ),
    getStorageIntegration: (storage_integration_id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/storage/{storage_integration_id}", {
          baseUrl: base,
          params: {
            header,
            path: {
              storage_integration_id: uuid.parse(storage_integration_id),
            },
          },
        }),
        success(
          models.storageIntegration.extend({
            id: z.literal(storage_integration_id),
          }),
        ),
      ),
    listAuditEvents: (
      query?: operations["listAuditEvents"]["parameters"]["query"],
    ) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/audit-events", {
          baseUrl: base,
          params: { header, query },
        }),
        success(z.array(models.auditEvent)).extend({ pagination }),
      ),
    listRetentionPolicies: () =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/retention-policies", {
          baseUrl: base,
          params: { header },
        }),
        success(models.retentionList),
      ),
  };
}
// Keep signing secrets, new tokens and storage keys out of mutation state.
export function platformActions(org: string, refresh: () => Promise<void>) {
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
  return {
    createAPICredential: (body: Schema["CreateAPICredential"]) =>
      write(success(models.createdCredential), 201, (api, o) =>
        api.POST("/v1/organizations/{organization_id}/credentials", {
          ...o,
          params: { header, path: { organization_id: org } },
          body,
        }),
      ),
    updateAPICredential: (
      credential_id: string,
      body: Schema["UpdateAPICredential"],
    ) =>
      write(
        success(models.credential.extend({ ID: z.literal(credential_id) })),
        200,
        (api, o) =>
          api.PATCH(
            "/v1/organizations/{organization_id}/credentials/{credential_id}",
            {
              ...o,
              params: {
                header,
                path: {
                  organization_id: org,
                  credential_id: uuid.parse(credential_id),
                },
              },
              body,
            },
          ),
      ),
    disableAPICredential: (credential_id: string) =>
      write(z.undefined(), 204, (api, o) =>
        api.DELETE(
          "/v1/organizations/{organization_id}/credentials/{credential_id}",
          {
            ...o,
            params: {
              header,
              path: {
                organization_id: org,
                credential_id: uuid.parse(credential_id),
              },
            },
          },
        ),
      ),
    createWebhook: (body: Schema["CreateWebhook"]) =>
      write(success(models.webhookSecret), 201, (api, o) =>
        api.POST("/v1/webhooks", { ...o, params: { header }, body }),
      ),
    updateWebhook: (webhook_id: string, body: Schema["UpdateWebhook"]) =>
      write(
        success(models.webhookEndpoint.extend({ id: z.literal(webhook_id) })),
        200,
        (api, o) =>
          api.PATCH("/v1/webhooks/{webhook_id}", {
            ...o,
            params: { header, path: { webhook_id: uuid.parse(webhook_id) } },
            body,
          }),
      ),
    deleteWebhook: (webhook_id: string) =>
      write(z.undefined(), 204, (api, o) =>
        api.DELETE("/v1/webhooks/{webhook_id}", {
          ...o,
          params: { header, path: { webhook_id: uuid.parse(webhook_id) } },
        }),
      ),
    rotateWebhookSecret: (webhook_id: string) =>
      write(success(models.webhookSecret), 200, (api, o) =>
        api.POST("/v1/webhooks/{webhook_id}/rotate-secret", {
          ...o,
          params: { header, path: { webhook_id: uuid.parse(webhook_id) } },
        }),
      ),
    testWebhook: (webhook_id: string) =>
      write(success(models.webhookTest), 200, (api, o) =>
        api.POST("/v1/webhooks/{webhook_id}/test", {
          ...o,
          params: { header, path: { webhook_id: uuid.parse(webhook_id) } },
        }),
      ),
    retryWebhookDelivery: (webhook_id: string, delivery_id: string) =>
      write(
        success(
          models.deliveryResponse.extend({
            endpoint_id: z.literal(webhook_id),
            id: z.literal(delivery_id),
          }),
        ),
        200,
        (api, o) =>
          api.POST("/v1/webhooks/{webhook_id}/deliveries/{delivery_id}/retry", {
            ...o,
            params: {
              header,
              path: {
                webhook_id: uuid.parse(webhook_id),
                delivery_id: uuid.parse(delivery_id),
              },
            },
          }),
      ),
    createStorageIntegration: (body: Schema["CreateStorage"]) =>
      write(success(models.storageIntegration), 201, (api, o) =>
        api.POST("/v1/storage", { ...o, params: { header }, body }),
      ),
    setRecordingPolicy: (
      storage_integration_id: string,
      body: Schema["RecordingPolicy"],
    ) =>
      write(z.undefined(), 204, (api, o) =>
        api.PUT("/v1/storage/{storage_integration_id}/recording", {
          ...o,
          params: {
            header,
            path: {
              storage_integration_id: uuid.parse(storage_integration_id),
            },
          },
          body,
        }),
      ),
    rotateStorageCredentials: (
      storage_integration_id: string,
      body: Schema["Credentials"],
    ) =>
      write(z.undefined(), 204, (api, o) =>
        api.PUT("/v1/storage/{storage_integration_id}/credentials", {
          ...o,
          params: {
            header,
            path: {
              storage_integration_id: uuid.parse(storage_integration_id),
            },
          },
          body,
        }),
      ),
    testStorageIntegration: (storage_integration_id: string) =>
      write(z.undefined(), 204, (api, o) =>
        api.POST("/v1/storage/{storage_integration_id}/test", {
          ...o,
          params: {
            header,
            path: {
              storage_integration_id: uuid.parse(storage_integration_id),
            },
          },
        }),
      ),
    setRetentionPolicy: (resource: Resource, body: Schema["UpsertRequest"]) =>
      write(
        success(
          models.retentionPolicy.extend({ resource: z.literal(resource) }),
        ),
        200,
        (api, o) =>
          api.PUT("/v1/retention-policies/{resource}", {
            ...o,
            params: { header, path: { resource } },
            body,
          }),
      ),
    deleteRetentionPolicy: (resource: Resource) =>
      write(z.undefined(), 204, (api, o) =>
        api.DELETE("/v1/retention-policies/{resource}", {
          ...o,
          params: { header, path: { resource } },
        }),
      ),
  };
}
