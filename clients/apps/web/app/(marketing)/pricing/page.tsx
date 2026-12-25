import { brandMetadata } from "@/lib/brand/metadata";
import type { Metadata } from "next";
import { MeteredUsage } from "@/components/pricing/metered-usage";
import { Pricing } from "@/components/pricing/pricing";
import { PricingComparison } from "@/components/pricing/pricing-comparison";

export const metadata: Metadata = {
  ...brandMetadata("pricing"),
  title: "Pricing",
  description:
    "Kegryn platform plans, metered runtime usage and call-bound identity pricing.",
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/pricing.md",
    },
  },
};

export default function PricingPage() {
  return (
    <main>
      <Pricing />
      <MeteredUsage />
      <PricingComparison />
    </main>
  );
}
