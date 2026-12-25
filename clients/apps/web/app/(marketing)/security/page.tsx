import type { Metadata } from "next";
import { Authorization } from "@/components/security/authorization";
import { DataProtection } from "@/components/security/data-protection";
import { Infrastructure } from "@/components/security/infrastructure";
import { SecurityHero } from "@/components/security/security-hero";
import { SecurityPrinciples } from "@/components/security/security-principles";
import { SecurityResources } from "@/components/security/security-resources";

export const metadata: Metadata = {
  openGraph: {
    images: [{ url: "/api/brand/og?page=security", width: 1200, height: 630 }],
  },
  twitter: {
    card: "summary_large_image",
    images: ["/api/brand/og?page=security"],
  },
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
