"use client";

import { Button } from "@kegryn/ui/components/button";
import { QueryClientProvider } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { Fragment, type ReactNode, useEffect, useState } from "react";
import { OrganizationContext, useMemberships } from "@/hooks/use-organization";
import { SessionContext, useSessionState } from "@/hooks/use-session";
import { ApiError } from "@/lib/api/error";
import { useAuthFlow } from "@/lib/auth/flow";
import { createQueryClient } from "@/lib/query/client";

type Children = { children: ReactNode };
type Area = "auth" | "dashboard" | "onboarding";
export function Providers({ children }: Children) {
  const [client] = useState(createQueryClient);
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

function Pending() {
  return (
    <p role="status" className="m-auto text-sm text-muted-foreground">
      Loading…
    </p>
  );
}

function Redirect({ to }: { to: "/" | "/login" | "/onboarding" }) {
  const router = useRouter();
  useEffect(() => router.replace(to), [router, to]);
  return <Pending />;
}

function Failure({ error, retry }: { error: Error; retry: () => unknown }) {
  const requestId = error instanceof ApiError && error.requestId;
  const delay = error instanceof ApiError ? error.cooldownMs : 0;
  const [, setTick] = useState(0);
  useEffect(() => {
    if (!delay) return;
    const timer = setTimeout(
      () => setTick((t) => t + 1),
      Math.min(delay, 2147483647),
    );
    return () => clearTimeout(timer);
  }, [delay]);
  return (
    <div className="m-auto grid gap-3 p-6">
      <p role="alert">
        {error instanceof ApiError
          ? error.message
          : "Unable to load your account."}
      </p>
      {requestId && (
        <code className="text-xs text-muted-foreground">
          Request {requestId}
        </code>
      )}
      <Button disabled={delay > 0} onClick={() => void retry()}>
        Try again
      </Button>
    </div>
  );
}

function FlowBoundary({ children }: Children) {
  const { current } = useAuthFlow();
  if (current.isPending) return <Pending />;
  if (current.isError)
    return <Failure error={current.error} retry={current.refetch} />;
  return children;
}

function OrganizationBoundary({
  sessionId,
  children,
}: Children & { sessionId: string }) {
  const value = useMemberships(sessionId);
  const { query, active } = value;
  if (query.isPending) return <Pending />;
  if (query.isError)
    return <Failure error={query.error} retry={query.refetch} />;
  if (!value.organizations.length) return <Redirect to="/onboarding" />;
  if (!active)
    return (
      <div className="m-auto grid gap-3">
        <p>Select an organization to continue.</p>
        {value.organizations.map((org) => (
          <Button key={org.id} onClick={() => value.switchOrganization(org.id)}>
            {org.name}
          </Button>
        ))}
      </div>
    );
  return (
    <OrganizationContext key={active.id} value={value}>
      {children}
    </OrganizationContext>
  );
}

export function SessionBoundary({ area, children }: Children & { area: Area }) {
  const value = useSessionState();
  return (
    <SessionContext value={value}>
      <SessionGate area={area} session={value.session}>
        {children}
      </SessionGate>
    </SessionContext>
  );
}

function SessionGate({
  area,
  session,
  children,
}: Children & {
  area: Area;
  session: ReturnType<typeof useSessionState>["session"];
}) {
  if (session.isPending) return <Pending />;
  if (session.isError)
    return <Failure error={session.error} retry={session.refetch} />;
  if (!session.data)
    return area === "auth" ? (
      <FlowBoundary>{children}</FlowBoundary>
    ) : (
      <Redirect to="/login" />
    );
  if (area === "auth") return <Redirect to="/" />;
  if (area === "onboarding")
    return <Fragment key={session.data.id}>{children}</Fragment>;
  return (
    <OrganizationBoundary key={session.data.id} sessionId={session.data.id}>
      {children}
    </OrganizationBoundary>
  );
}
