"use client";
import { useQueryClient } from "@tanstack/react-query";
import { mediaActions, mediaQueries } from "@/lib/api/media";
import { keys } from "@/lib/query/keys";
import { useOrganization } from "./use-organization";

export function useMedia() {
  const client = useQueryClient();
  const { active, queryKey } = useOrganization();
  const session = queryKey[1];
  const refresh = () =>
    client.invalidateQueries({ queryKey: keys.media(session, active.id) });
  return {
    queries: mediaQueries(session, active.id),
    actions: mediaActions(active.id, refresh),
    refresh,
  };
}
