import type { Metadata } from "next";
import { ComparisonLayout } from "@/components/compare/comparison-layout";
import { comparisons } from "@/lib/comparisons";

export const metadata: Metadata = {
  title: "Kegryn vs. Bland AI: Unbundled Runtime",
  description:
    "Compare Kegryn and Bland AI across call-bound authorization, infrastructure ownership and production voice agent deployment.",
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/compare/bland.md",
    },
  },
};

export default function Page() {
  return <ComparisonLayout comparison={comparisons.bland} />;
}
