import { brandMetadata } from "@/lib/brand/metadata";
import type { Metadata } from "next";
import { BenchmarkHero } from "@/components/benchmarks/benchmark-hero";
import { Methodology } from "@/components/benchmarks/methodology";
import { Metrics } from "@/components/benchmarks/metrics";
import { Results } from "@/components/benchmarks/results";

export const metadata: Metadata = {
  ...brandMetadata("benchmarks"),
  title: "Benchmarks",
  description:
    "Explore the planned methodology for measuring Kegryn voice runtime performance and call-bound authorization.",
  robots: { index: false, follow: true },
};

export default function BenchmarksPage() {
  return (
    <main>
      <BenchmarkHero />
      <Metrics />
      <Methodology />
      <Results />
    </main>
  );
}
