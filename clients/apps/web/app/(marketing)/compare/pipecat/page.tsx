import { brandMetadata } from "@/lib/brand/metadata";
import type { Metadata } from "next";
import { ComparisonLayout } from "@/components/compare/comparison-layout";
import { pipecat } from "@/lib/comparisons/pipecat";

export const metadata: Metadata = {
  ...brandMetadata("compare-pipecat"),
  title: "Kegryn vs. Pipecat: Telephony & Identity",
  description:
    "Compare Kegryn and Pipecat across call-bound authorization, infrastructure ownership and production voice agent deployment.",
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/compare/pipecat.md",
    },
  },
};

export default function Page() {
  return <ComparisonLayout comparison={pipecat} />;
}
