import { brandMetadata } from "@/lib/brand/metadata";
import type { Metadata } from "next";
import { Authorization } from "@/components/security/authorization";
import { DataProtection } from "@/components/security/data-protection";
import { Infrastructure } from "@/components/security/infrastructure";
import { SecurityPrinciples } from "@/components/security/security-principles";
import { SecurityResources } from "@/components/security/security-resources";
import { SecurityHero } from "@/components/security/security-hero";

export const metadata: Metadata = {
  ...brandMetadata("security"),
  title: "Security",
  description:
    "Explore Kegryn's zero-trust authorization and call-bound identity architecture for autonomous voice agents.",
};

export default function SecurityPage() {
  return (
    <main>
      <SecurityHero />
      <Authorization />
      <SecurityPrinciples />
      <Infrastructure />
      <DataProtection />
      <SecurityResources />
    </main>
  );
}
