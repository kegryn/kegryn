"use client";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { createContext, useContext, useEffect, useState } from "react";
import type { z } from "zod";
import { listOrganizations, type Method, request } from "@/lib/api/client";
import type { RequestOptions } from "@/lib/api/types";
import { keys } from "@/lib/query/keys";

export function useMemberships(sessionId: string) {
  const client = useQueryClient();
  const [selected, setSelected] = useState<string>();
  const query = useQuery({
    queryKey: keys.organizations(sessionId),
    queryFn: ({ signal }) => listOrganizations(signal),
  });
  const list = query.data ?? [];
  const active = selected ? list.find((org) => org.id === selected) : list[0];

  useEffect(() => {
    if (!selected && active) setSelected(active.id);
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

  return {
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
  if (!context?.active || !context.queryKey)
    throw new Error("Missing organization provider");
  const { active, queryKey } = context;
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
  return { ...context, active, queryKey, request: organizationRequest };
}
