import { brandVersion } from "@/lib/brand/tokens";
import type { Metadata } from "next";
import { ComparisonLayout } from "@/components/compare/comparison-layout";
import { vapi } from "@/lib/comparisons/vapi";

export const metadata: Metadata = {
  openGraph: {
    images: [{ url: `/api/brand/og?page=compare-vapi&v=${brandVersion}`, width: 1200, height: 630 }],
  },
  twitter: {
    card: "summary_large_image",
    images: [`/api/brand/og?page=compare-vapi&v=${brandVersion}`],
  },
  title: "Kegryn vs. Vapi: Pricing & Security",
  description:
    "Compare Kegryn and Vapi across call-bound authorization, infrastructure ownership and production voice agent deployment.",
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/compare/vapi.md",
    },
  },
};

export default function Page() {
  return <ComparisonLayout comparison={vapi} />;
}
