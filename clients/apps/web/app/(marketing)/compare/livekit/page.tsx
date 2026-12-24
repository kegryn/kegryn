import type { Metadata } from "next";
import { ComparisonLayout } from "@/components/compare/comparison-layout";
import { comparisons } from "@/lib/comparisons";

export const metadata: Metadata = {
  title: "Kegryn vs. LiveKit Agents: Runtime Security",
  description:
    "Compare Kegryn and LiveKit Agents across call-bound authorization, infrastructure ownership and production voice agent deployment.",
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/compare/livekit.md",
    },
  },
};

export default function Page() {
  return <ComparisonLayout comparison={comparisons.livekit} />;
}
