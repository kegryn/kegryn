"use client";
import { useQueryClient } from "@tanstack/react-query";
import { agentActions, agentQueries } from "@/lib/api/agents";
import { keys } from "@/lib/query/keys";
import { useOrganization } from "./use-organization";

export function useAgents() {
  const client = useQueryClient();
  const { active, queryKey } = useOrganization();
  const session = queryKey[1];
  const refresh = () =>
    client.invalidateQueries({ queryKey: keys.agents(session, active.id) });
  return {
    queries: agentQueries(session, active.id),
    actions: agentActions(active.id, refresh),
    refresh,
  };
}
