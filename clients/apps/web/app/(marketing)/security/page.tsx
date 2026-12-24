import type { Metadata } from "next";
import { SecurityHero } from "@/components/security/security-hero";

export const metadata: Metadata = {
  title: "Security",
  description:
    "Explore Kegryn's zero-trust authorization and call-bound identity architecture for autonomous voice agents.",
};

export default function SecurityPage() {
  return (
    <main>
      <SecurityHero />
    </main>
  );
}
