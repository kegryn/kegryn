import type { ReactNode } from "react";
import { SessionBoundary } from "@/components/providers";

export default function OnboardingLayout({
  children,
}: {
  children: ReactNode;
}) {
  return <SessionBoundary area="onboarding">{children}</SessionBoundary>;
}
