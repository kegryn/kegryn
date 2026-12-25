import { brandVersion } from "@/lib/brand/tokens";
import type { Metadata } from "next";
import { ComparisonLayout } from "@/components/compare/comparison-layout";
import { pipecat } from "@/lib/comparisons/pipecat";

export const metadata: Metadata = {
  openGraph: {
    images: [{ url: `/api/brand/og?page=compare-pipecat&v=${brandVersion}`, width: 1200, height: 630 }],
  },
  twitter: {
    card: "summary_large_image",
    images: [`/api/brand/og?page=compare-pipecat&v=${brandVersion}`],
  },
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
