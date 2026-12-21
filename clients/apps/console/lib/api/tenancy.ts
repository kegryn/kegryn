import type { components, operations } from "@kegryn/api";
import {
  type QueryFunction,
  type QueryKey,
  queryOptions,
} from "@tanstack/react-query";
import { z } from "zod";
import { keys } from "@/lib/query/keys";
import { contract, queries, send } from "./client";
import { ApiError } from "./error";

type Schema = components["schemas"];
const timestamp = z.iso.datetime({ offset: true });
const role = z.enum(["owner", "admin", "member"]);
const organization = z.object({
  id: z.uuid(),
  name: z.string(),
  email: z.string(),
  role,
  status: z.string(),
  created_at: timestamp,
  updated_at: timestamp,
}) satisfies z.ZodType<Schema["Organization"]>;
const member = z.object({
  user_id: z.uuid(),
  role,
  status: z.string(),
  created_at: timestamp,
  updated_at: timestamp,
}) satisfies z.ZodType<Schema["Member"]>;
const invitation = z.object({
  id: z.uuid(),
  email: z.string(),
  role: z.enum(["admin", "member"]),
  status: z.string(),
  expires_at: timestamp,
}) satisfies z.ZodType<Schema["Invitation"]>;
const pagination = z.object({
  limit: z.number(),
  offset: z.number(),
  has_more: z.boolean(),
});
function success<T extends z.ZodType>(data: T) {
  return z.object({ success: z.literal(true), data });
}

const orgPath = "/v1/organizations/{organization_id}";
const membersPath = "/v1/organizations/{organization_id}/members";
const memberPath = "/v1/organizations/{organization_id}/members/{user_id}";
const invitationsPath = "/v1/organizations/{organization_id}/invitations";

function scope(id: string) {
  const organization_id = z.uuid().parse(id);
  return {
    path: { organization_id },
    header: { "X-Organization-ID": organization_id },
  };
}

// Keep session and organization prefixes for logout and tenant switches.
// The generated query function reads its HTTP method and URL from its own key.
function scopedQuery<K extends QueryKey, T, U>(
  prefix: QueryKey,
  generated: { queryKey: K; queryFn: QueryFunction<T, K> },
  schema: z.ZodType<U>,
) {
  return queryOptions({
    queryKey: [...prefix, ...generated.queryKey],
    queryFn: (ctx) =>
      send(ctx.signal, async (signal) => {
        const result = await generated.queryFn({
          ...ctx,
          queryKey: generated.queryKey,
          signal,
        });
        const parsed = schema.safeParse(result);
        if (!parsed.success)
          throw new ApiError(
            200,
            "INVALID_RESPONSE",
            "Unexpected server response.",
          );
        return parsed.data;
      }),
  });
}

function baseUrl() {
  return typeof location === "undefined" ? "/api" : `${location.origin}/api`;
}

export function organizationList(session: string) {
  return {
    ...scopedQuery(
      keys.organizations(session),
      queries.queryOptions("get", "/v1/organizations", { baseUrl: baseUrl() }),
      success(z.array(organization)),
    ),
    select: (result: Schema["SuccessListOrganization"]) => result.data,
  };
}

export function organizationQueries(session: string, id: string) {
  const prefix = keys.organization(session, id);
  const params = scope(id);
  const base = baseUrl();
  return {
    details: () =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", orgPath, { baseUrl: base, params }),
        success(organization),
      ),
    members: (query?: operations["listMembers"]["parameters"]["query"]) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", membersPath, {
          baseUrl: base,
          params: { ...params, query },
        }),
        success(z.array(member)).extend({ pagination }),
      ),
    member: (user: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", memberPath, {
          baseUrl: base,
          params: {
            ...params,
            path: { ...params.path, user_id: z.uuid().parse(user) },
          },
        }),
        success(member),
      ),
    invitations: (
      query?: operations["listInvitations"]["parameters"]["query"],
    ) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", invitationsPath, {
          baseUrl: base,
          params: { ...params, query },
        }),
        success(z.array(invitation)).extend({ pagination }),
      ),
  };
}

export function createOrganization(body: Schema["CreateOrganization"]) {
  return contract(success(organization), (api, options) =>
    api.POST("/v1/organizations", { ...options, body }),
  );
}

// Keep invitation tokens out of query keys and mutation state.
export function acceptInvitation(token: string) {
  return contract(z.undefined(), (api, options) =>
    api.POST("/v1/invitations/accept", { ...options, body: { token } }),
  );
}

export function organizationActions(id: string, refresh: () => Promise<void>) {
  async function write<T>(
    schema: z.ZodType<T>,
    call: Parameters<typeof contract<T>>[1],
  ) {
    const result = await contract(schema, call);
    await refresh();
    return result;
  }

  const params = scope(id);
  const userParams = (user: string) => ({
    ...params,
    path: { ...params.path, user_id: z.uuid().parse(user) },
  });
  return {
    update: (body: Schema["UpdateOrganization"]) =>
      write(success(organization), (api, options) =>
        api.PATCH(orgPath, { ...options, params, body }),
      ),
    remove: () =>
      write(z.undefined(), (api, options) =>
        api.DELETE(orgPath, { ...options, params }),
      ),
    transfer: (body: Schema["TransferOwnership"]) =>
      write(z.undefined(), (api, options) =>
        api.POST("/v1/organizations/{organization_id}/transfer", {
          ...options,
          params,
          body,
        }),
      ),
    addMember: (body: Schema["AddMember"]) =>
      write(success(member), (api, options) =>
        api.POST(membersPath, { ...options, params, body }),
      ),
    updateRole: (user: string, body: Schema["UpdateMemberRole"]) =>
      write(success(member), (api, options) =>
        api.PATCH(memberPath, { ...options, params: userParams(user), body }),
      ),
    removeMember: (user: string) =>
      write(z.undefined(), (api, options) =>
        api.DELETE(memberPath, { ...options, params: userParams(user) }),
      ),
    invite: (body: Schema["CreateInvitation"]) =>
      write(success(invitation), (api, options) =>
        api.POST(invitationsPath, { ...options, params, body }),
      ),
    revokeInvitation: (invitationId: string) =>
      write(z.undefined(), (api, options) =>
        api.DELETE(
          "/v1/organizations/{organization_id}/invitations/{invitation_id}",
          {
            ...options,
            params: {
              ...params,
              path: {
                ...params.path,
                invitation_id: z.uuid().parse(invitationId),
              },
            },
          },
        ),
      ),
  };
}
