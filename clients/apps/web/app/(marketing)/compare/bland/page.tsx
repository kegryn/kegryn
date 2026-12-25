import { brandMetadata } from "@/lib/brand/metadata";
import type { Metadata } from "next";
import { ComparisonLayout } from "@/components/compare/comparison-layout";
import { bland } from "@/lib/comparisons/bland";

export const metadata: Metadata = {
  ...brandMetadata("compare-bland"),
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
  return <ComparisonLayout comparison={bland} />;
}
