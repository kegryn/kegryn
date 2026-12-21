import type { ReactNode } from "react";
import { SessionBoundary } from "@/components/providers";

export default function AuthLayout({ children }: { children: ReactNode }) {
  return <SessionBoundary area="auth">{children}</SessionBoundary>;
}
