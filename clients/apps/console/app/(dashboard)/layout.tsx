import type { ReactNode } from "react";
import { SessionBoundary } from "@/components/providers";

export default function DashboardLayout({ children }: { children: ReactNode }) {
  return <SessionBoundary area="dashboard">{children}</SessionBoundary>;
}
