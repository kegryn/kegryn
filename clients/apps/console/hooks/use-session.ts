"use client";
import {
  type QueryClient,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { createContext, useContext, useEffect } from "react";
import { ApiError } from "@/lib/api/error";
import { currentSession, revokeSession } from "@/lib/auth/session";
import { keys } from "@/lib/query/keys";

const channelName = "kegryn-session";

export async function refreshSession(client: QueryClient, notify = true) {
  await client.cancelQueries({ queryKey: keys.session });
  client.removeQueries({ queryKey: ["private"] });
  client.removeQueries({ queryKey: keys.flow });
  if (notify && typeof BroadcastChannel !== "undefined") {
    const channel = new BroadcastChannel(channelName);
    channel.postMessage("changed");
    channel.close();
  }
  await client.resetQueries({ queryKey: keys.session });
}

export function useSessionState() {
  const client = useQueryClient();
  const session = useQuery({
    queryKey: keys.session,
    queryFn: ({ signal }) => currentSession(signal),
    staleTime: 0,
    refetchInterval: (query) => {
      const { error, data: current } = query.state;
      if (error instanceof ApiError && error.cooldownMs)
        return Math.max(60000, error.cooldownMs);
      if (!current) return false;
      return Math.min(
        60_000,
        Math.max(5_000, Date.parse(current.expires_at) - Date.now()),
      );
    },
  });

  useEffect(() => {
    if (typeof BroadcastChannel === "undefined") return;
    const channel = new BroadcastChannel(channelName);
    channel.onmessage = () => void refreshSession(client, false);
    return () => channel.close();
  }, [client]);

  const id = session.data?.id;
  useEffect(() => {
    client.removeQueries({
      predicate: (q) => q.queryKey[0] === "private" && q.queryKey[1] !== id,
    });
  }, [client, id]);

  const logout = useMutation({
    mutationFn: revokeSession,
    onSuccess: () => refreshSession(client),
  });
  return { session, logout };
}

export const SessionContext = createContext<ReturnType<
  typeof useSessionState
> | null>(null);

export function useSession() {
  const value = useContext(SessionContext);
  if (!value) throw new Error("Missing session provider");
  return value;
}
