import { PageHeader } from "@/components/layout/page-header";
import { Section } from "@/components/layout/section";

export function BenchmarkHero() {
  return (
    <Section>
      <PageHeader
        title="Benchmarks"
        description="Measuring voice runtime performance."
      />
      <p className="max-w-2xl text-muted-foreground">
        Benchmark methodology is in development. No measured results have been
        published.
      </p>
    </Section>
  );
}
