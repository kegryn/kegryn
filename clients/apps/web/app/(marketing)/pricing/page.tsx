import type { Metadata } from "next";

export const metadata: Metadata = {
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/pricing.md",
    },
  },
};

export default function PricingPage() {
  return <h1>hello pricing</h1>;
}
