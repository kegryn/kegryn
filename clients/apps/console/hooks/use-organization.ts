"use client";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { createContext, useContext, useEffect, useState } from "react";
import type { z } from "zod";
import { type Method, request } from "@/lib/api/client";
import {
  acceptInvitation,
  createOrganization,
  organizationActions,
  organizationList,
  organizationQueries,
} from "@/lib/api/tenancy";
import type { RequestOptions } from "@/lib/api/types";
import { keys } from "@/lib/query/keys";

export function useMemberships(sessionId: string) {
  const client = useQueryClient();
  const [selected, setSelected] = useState<string>();
  const query = useQuery(organizationList(sessionId));
  const list = query.data ?? [];
  const active = list.find((org) => org.id === selected) ?? list[0];

  useEffect(() => {
    if (active && selected !== active.id) setSelected(active.id);
  }, [active, selected]);

  function switchOrganization(id: string) {
    if (!list.some((org) => org.id === id))
      throw new Error("Unknown organization");
    if (active?.id === id) return;
    if (active) {
      const queryKey = keys.organization(sessionId, active.id);
      void client.cancelQueries({ queryKey });
      client.removeQueries({ queryKey });
    }
    setSelected(id);
  }

  async function refreshMemberships() {
    await client.invalidateQueries({ queryKey: keys.organizations(sessionId) });
  }
  async function refreshOrganization(id: string) {
    await Promise.all([
      refreshMemberships(),
      client.invalidateQueries({ queryKey: keys.organization(sessionId, id) }),
    ]);
  }
  return {
    create: async (body: Parameters<typeof createOrganization>[0]) => {
      const result = await createOrganization(body);
      await refreshMemberships();
      return result.data;
    },
    accept: async (token: string) => {
      await acceptInvitation(token);
      await refreshMemberships();
    },
    resources: active ? organizationQueries(sessionId, active.id) : undefined,
    actions: active
      ? organizationActions(active.id, () => refreshOrganization(active.id))
      : undefined,
    query,
    organizations: list,
    active,
    switchOrganization,
    queryKey: active ? keys.organization(sessionId, active.id) : undefined,
  };
}

export const OrganizationContext = createContext<ReturnType<
  typeof useMemberships
> | null>(null);

export function useOrganization() {
  const context = useContext(OrganizationContext);
  if (
    !context?.active ||
    !context.queryKey ||
    !context.resources ||
    !context.actions
  )
    throw new Error("Missing organization provider");
  const { active, queryKey, resources, actions } = context;
  function organizationRequest<T>(
    method: Method,
    path: `/${string}`,
    schema: z.ZodType<T>,
    options: Omit<RequestOptions, "organizationId"> & { body?: unknown } = {},
  ) {
    return request(method, path, schema, {
      ...options,
      organizationId: active.id,
    });
  }
  return {
    ...context,
    active,
    queryKey,
    resources,
    actions,
    request: organizationRequest,
  };
}
