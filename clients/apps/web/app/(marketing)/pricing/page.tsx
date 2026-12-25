import { brandVersion } from "@/lib/brand/tokens";
import type { Metadata } from "next";
import { MeteredUsage } from "@/components/pricing/metered-usage";
import { Pricing } from "@/components/pricing/pricing";
import { PricingComparison } from "@/components/pricing/pricing-comparison";

export const metadata: Metadata = {
  openGraph: {
    images: [{ url: `/api/brand/og?page=pricing&v=${brandVersion}`, width: 1200, height: 630 }],
  },
  twitter: {
    card: "summary_large_image",
    images: [`/api/brand/og?page=pricing&v=${brandVersion}`],
  },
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
