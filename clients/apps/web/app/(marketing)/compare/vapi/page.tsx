import type { Metadata } from "next";
import { ComparisonLayout } from "@/components/compare/comparison-layout";
import { comparisons } from "@/lib/comparisons";

export const metadata: Metadata = {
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
  return <ComparisonLayout comparison={comparisons.vapi} />;
}
