"use client";
import { useQueryClient } from "@tanstack/react-query";
import { platformActions, platformQueries } from "@/lib/api/platform";
import { keys } from "@/lib/query/keys";
import { useOrganization } from "./use-organization";

export function usePlatform() {
  const client = useQueryClient();
  const { active, queryKey } = useOrganization();
  const session = queryKey[1];
  const refresh = () =>
    client.invalidateQueries({ queryKey: keys.platform(session, active.id) });
  return {
    queries: platformQueries(session, active.id),
    actions: platformActions(active.id, refresh),
    refresh,
  };
}
