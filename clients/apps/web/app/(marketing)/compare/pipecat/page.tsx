import type { Metadata } from "next";
import { ComparisonLayout } from "@/components/compare/comparison-layout";
import { comparisons } from "@/lib/comparisons";

export const metadata: Metadata = {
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
  return <ComparisonLayout comparison={comparisons.pipecat} />;
}
