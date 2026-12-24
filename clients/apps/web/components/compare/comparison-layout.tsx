import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { Section } from "@/components/layout/section";
import { sharedSections } from "@/lib/comparisons";
import type { Comparison } from "@/lib/comparisons/types";
import { ComparisonSources } from "./comparison-sources";
import { ComparisonTable } from "./comparison-table";

export function ComparisonLayout({ comparison }: { comparison: Comparison }) {
  return (
    <main>
      <Section>
        <header className="flex max-w-3xl flex-col gap-stack">
          <Link
            href="/compare"
            className="text-sm text-muted-foreground hover:text-foreground"
          >
            All comparisons
          </Link>
          <h1 className="text-display font-medium">
            Kegryn vs. {comparison.name}
          </h1>
          <p className="text-lg text-muted-foreground">{comparison.overview}</p>
          <div className="flex flex-wrap gap-3">
            <Button render={<Link href="/pricing" />} nativeButton={false}>
              View pricing
            </Button>
            <Button
              variant="outline"
              render={<Link href="/contact" />}
              nativeButton={false}
            >
              Contact sales
            </Button>
          </div>
        </header>
        <ComparisonTable comparison={comparison} />
      </Section>
      <Section title="Architecture and security" className="border-t">
        <div className="grid gap-stack md:grid-cols-2">
          {[
            ...sharedSections.filter(
              (section) => section.title !== "Kegryn cost model",
            ),
            ...comparison.sections.filter(
              (section) => section.title === "Security and data ownership",
            ),
          ].map((section) => (
            <section key={section.title} className="flex flex-col gap-3">
              <h3 className="text-heading font-medium">{section.title}</h3>
              <p className="leading-relaxed text-muted-foreground">
                {section.body}
              </p>
            </section>
          ))}
        </div>
      </Section>
      <Section title="Runtime economics" className="border-t">
        <div className="grid gap-stack md:grid-cols-2">
          {[
            ...comparison.sections.filter(
              (section) => section.title === "Pricing and runtime economics",
            ),
            ...sharedSections.filter(
              (section) => section.title === "Kegryn cost model",
            ),
          ].map((section) => (
            <section key={section.title} className="flex flex-col gap-3">
              <h3 className="text-heading font-medium">{section.title}</h3>
              <p className="leading-relaxed text-muted-foreground">
                {section.body}
              </p>
            </section>
          ))}
        </div>
      </Section>
      <Section title="Deployment trade-offs" className="border-t">
        <p className="max-w-3xl leading-relaxed text-muted-foreground">
          {
            comparison.sections.find(
              (section) => section.title === "Deployment trade-offs",
            )?.body
          }
        </p>
      </Section>
      <ComparisonSources sources={comparison.sources} />
    </main>
  );
}
