import { brandMetadata } from "@/lib/brand/metadata";
import type { Metadata } from "next";
import { ComparisonLayout } from "@/components/compare/comparison-layout";
import { vapi } from "@/lib/comparisons/vapi";

export const metadata: Metadata = {
  ...brandMetadata("compare-vapi"),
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
