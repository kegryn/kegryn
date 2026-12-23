"use client";
import { useQueryClient } from "@tanstack/react-query";
import { telephonyActions, telephonyQueries } from "@/lib/api/telephony";
import { keys } from "@/lib/query/keys";
import { useOrganization } from "./use-organization";

export function useTelephony() {
  const client = useQueryClient();
  const { active, queryKey } = useOrganization();
  const session = queryKey[1];
  const refresh = () =>
    client.invalidateQueries({ queryKey: keys.telephony(session, active.id) });
  return {
    queries: telephonyQueries(session, active.id),
    actions: telephonyActions(active.id, refresh),
    refresh,
  };
}
