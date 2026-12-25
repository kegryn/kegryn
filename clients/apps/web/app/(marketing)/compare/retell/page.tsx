import type { Metadata } from "next";
import { ComparisonLayout } from "@/components/compare/comparison-layout";
import { retell } from "@/lib/comparisons/retell";

export const metadata: Metadata = {
  openGraph: {
    images: [
      { url: "/api/brand/og?page=compare-retell", width: 1200, height: 630 },
    ],
  },
  twitter: {
    card: "summary_large_image",
    images: ["/api/brand/og?page=compare-retell"],
  },
  title: "Kegryn vs. Retell AI: BYOC & Privacy",
  description:
    "Compare Kegryn and Retell AI across call-bound authorization, infrastructure ownership and production voice agent deployment.",
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/compare/retell.md",
    },
  },
};

export default function Page() {
  return <ComparisonLayout comparison={retell} />;
}
