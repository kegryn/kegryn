import { brandMetadata } from "@/lib/brand/metadata";
import type { Metadata } from "next";
import { ComparisonLayout } from "@/components/compare/comparison-layout";
import { livekit } from "@/lib/comparisons/livekit";

export const metadata: Metadata = {
  ...brandMetadata("compare-livekit"),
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
  return <ComparisonLayout comparison={livekit} />;
}
