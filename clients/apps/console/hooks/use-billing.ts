"use client";
import { useQueryClient } from "@tanstack/react-query";
import { billingActions, billingQueries } from "@/lib/api/billing";
import { keys } from "@/lib/query/keys";
import { useOrganization } from "./use-organization";

export function useBilling() {
  const client = useQueryClient();
  const { active, queryKey } = useOrganization();
  const session = queryKey[1];
  const refresh = () =>
    client.invalidateQueries({ queryKey: keys.billing(session, active.id) });
  return {
    queries: billingQueries(session, active.id),
    actions: billingActions(active.id, refresh),
    refresh,
  };
}
