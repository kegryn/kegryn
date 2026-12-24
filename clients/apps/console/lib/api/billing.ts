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
const timestamp = z.iso.datetime({ offset: true });
const integer = z.int();
const plan = z.enum(["sandbox", "core", "shield", "sovereign"]);
const features = z.object({
  byos_audio: z.boolean(),
  custom_token_policies: z.boolean(),
  dedicated_infrastructure: z.boolean(),
  multi_trunk_failover: z.boolean(),
  private_networking: z.boolean(),
  sso: z.boolean(),
}) satisfies z.ZodType<Schema["PlanFeatures"]>;
const entitlements = z.object({
  plan,
  features,
  concurrent_calls: integer,
  seats: integer,
  max_log_retention_days: integer,
  runtime_second_micros: integer,
  authorization_token_micros: integer,
}) satisfies z.ZodType<Schema["Entitlements"]>;
const offer = entitlements
  .partial()
  .required({ plan: true, features: true })
  .extend({
    custom_terms: z.boolean().optional(),
    minimum_concurrent_calls: integer.optional(),
    monthly_price_micros: integer.optional(),
    monthly_credit_micros: integer.optional(),
    minimum_monthly_price_micros: integer.optional(),
    minimum_top_up_micros: integer.optional(),
    extra_line_monthly_price_micros: integer.optional(),
    max_extra_lines: integer.optional(),
  }) satisfies z.ZodType<Schema["PlanOffer"]>;
const subscription = z
  .object({
    plan: z.enum(["core", "shield", "sovereign"]),
    status: z.enum(["active", "past_due", "paused", "canceled"]),
    extra_lines: integer,
    funded_extra_lines: integer,
    period_start: timestamp.nullable(),
    period_end: timestamp.nullable(),
    scheduled_action: z.string().nullable(),
    scheduled_at: timestamp.nullable(),
    failed_period_start: timestamp.nullable(),
  })
  .nullable() satisfies z.ZodType<Schema["Subscription"]>;
const limits = z.object({
  daily_limit_micros: integer,
  monthly_limit_micros: integer,
  max_call_seconds: integer,
}) satisfies z.ZodType<Schema["Limits"]>;
const recharge = z.object({
  auto_recharge: z.boolean(),
  threshold_micros: integer,
  recharge_micros: integer,
  recharge_limit_micros: integer,
}) satisfies z.ZodType<Schema["RechargeSettings"]>;
const wallet = recharge.extend({
  max_call_seconds: integer,
  daily_limit_micros: integer,
  usage_limit_micros: integer,
  monthly_micros: integer,
  prepaid_micros: integer,
  daily_spent_micros: integer,
  spent_micros: integer,
  held_micros: integer,
  low_balance: z.boolean(),
  ledger_mismatch: z.boolean(),
  spending_blocked: z.boolean(),
  prepaid_debt_micros: integer,
  monthly_debt_micros: integer,
  last_recharge_status: z.string().optional(),
}) satisfies z.ZodType<Schema["Snapshot"]>;
const usage = z.object({
  id: z.uuid(),
  meter: z.enum(["runtime_second", "authorization_token"]),
  quantity: integer,
  unit_price_micros: integer,
  amount_micros: integer,
  occurred_at: timestamp,
}) satisfies z.ZodType<Schema["UsageEntry"]>;
const ledger = z.object({
  id: z.uuid(),
  bucket: z.enum(["monthly", "prepaid"]),
  kind: z.enum(["topup", "grant", "usage", "expiry", "adjustment", "refund"]),
  amount_micros: integer,
  created_at: timestamp,
}) satisfies z.ZodType<Schema["LedgerEntry"]>;
const link = success(z.object({ url: z.url({ protocol: /^https$/ }) }));

function scope(org: string) {
  return { header: { "X-Organization-ID": z.uuid().parse(org) } };
}

export function billingQueries(session: string, org: string) {
  const prefix = keys.billing(session, org);
  const params = scope(org);
  const init = { baseUrl: baseUrl(), params };
  const overview = z.object({
    organization_id: z.literal(org),
    currency: z.literal("USD"),
    entitlements,
    wallet,
    subscription,
  });
  return {
    overview: () =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/billing", init),
        success(overview),
      ),
    plans: () =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/billing/plans", init),
        success(
          z.object({ currency: z.literal("USD"), plans: z.array(offer) }),
        ),
      ),
    entitlements: () =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/billing/entitlements", init),
        success(entitlements),
      ),
    subscription: () =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/billing/subscription", init),
        success(z.object({ subscription })),
      ),
    wallet: () =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/billing/wallet", init),
        success(wallet),
      ),
    limits: () =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/billing/limits", init),
        success(limits),
      ),
    autoRecharge: () =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/billing/auto-recharge", init),
        success(recharge),
      ),
    ledger: (query?: operations["listBillingLedger"]["parameters"]["query"]) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/billing/ledger", {
          ...init,
          params: { ...params, query },
        }),
        success(z.array(ledger)).extend({ pagination }),
      ),
    usage: (query?: operations["listBillingUsage"]["parameters"]["query"]) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/billing/usage", {
          ...init,
          params: { ...params, query },
        }),
        success(z.array(usage)).extend({ pagination }),
      ),
  };
}

export function billingActions(org: string, refresh: () => Promise<void>) {
  const params = scope(org);
  // Paddle changes are asynchronous. Only server reads establish funded capacity.
  async function write(
    status: 202 | 204,
    call: Parameters<typeof contract>[1],
  ) {
    await contract(z.undefined(), call, undefined, status);
    await refresh();
  }
  return {
    updateLimits: (body: Schema["LimitsPatch"]) =>
      write(204, (api, o) =>
        api.PATCH("/v1/billing/limits", { ...o, params, body }),
      ),
    setAutoRecharge: (body: Schema["RechargeSettings"]) =>
      write(204, (api, o) =>
        api.PUT("/v1/billing/auto-recharge", { ...o, params, body }),
      ),
    setConcurrency: (body: Schema["LineRequest"]) =>
      write(202, (api, o) =>
        api.PUT("/v1/billing/subscription/concurrency", { ...o, params, body }),
      ),
    changePlan: (body: Schema["ChangeRequest"]) =>
      write(202, (api, o) =>
        api.POST("/v1/billing/subscription/change", { ...o, params, body }),
      ),
    cancel: () =>
      write(202, (api, o) =>
        api.POST("/v1/billing/subscription/cancel", { ...o, params }),
      ),
    pause: () =>
      write(202, (api, o) =>
        api.POST("/v1/billing/subscription/pause", { ...o, params }),
      ),
    resume: () =>
      write(202, (api, o) =>
        api.POST("/v1/billing/subscription/resume", { ...o, params }),
      ),
    checkout: (body: Schema["CheckoutRequest"]) =>
      contract(
        link,
        (api, o) => api.POST("/v1/billing/checkout", { ...o, params, body }),
        undefined,
        201,
      ),
    topUp: (body: Schema["TopUpRequest"]) =>
      contract(
        link,
        (api, o) => api.POST("/v1/billing/top-up", { ...o, params, body }),
        undefined,
        201,
      ),
    portal: () =>
      contract(
        link,
        (api, o) => api.POST("/v1/billing/portal", { ...o, params }),
        undefined,
        200,
      ),
  };
}
