import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { PageHeader } from "@/components/layout/page-header";
import { Section } from "@/components/layout/section";
import { sharedSections } from "@/lib/comparisons";
import type { Comparison } from "@/lib/comparisons/types";
import { ComparisonSources } from "./comparison-sources";
import { ComparisonTable } from "./comparison-table";

type ComparisonSection = Comparison["sections"][number];

function pickSections(
  sections: ComparisonSection[],
  titles: string[],
): ComparisonSection[] {
  return titles.flatMap((title) =>
    sections.filter((section) => section.title === title),
  );
}

function SectionGrid({ sections }: { sections: ComparisonSection[] }) {
  return (
    <div className="grid gap-stack md:grid-cols-2">
      {sections.map((section) => (
        <section key={section.title} className="flex flex-col gap-3">
          <h3 className="text-heading font-medium">{section.title}</h3>
          <p className="leading-relaxed text-muted-foreground">
            {section.body}
          </p>
        </section>
      ))}
    </div>
  );
}

export function ComparisonLayout({ comparison }: { comparison: Comparison }) {
  const architectureAndSecurity = [
    ...pickSections(sharedSections, [
      "Zero standing agent credentials",
      "Infrastructure sovereignty",
      "Production privacy and telephony",
    ]),
    ...pickSections(comparison.sections, [
      "Architecture",
      "Security and data ownership",
      "Authorization and tool access",
    ]),
  ];
  const telephonyAndDeployment = pickSections(comparison.sections, [
    "Telephony",
    "Deployment trade-offs",
  ]);
  const competitorPricing = pickSections(comparison.sections, [
    "Pricing and runtime economics",
  ]);
  const kegrynEconomics = pickSections(sharedSections, [
    "Kegryn plans and billing limits",
    "Kegryn cost model",
  ]);

  return (
    <main>
      <Section>
        <PageHeader
          title={`Kegryn vs. ${comparison.name}`}
          description="Compare architecture, authorization and runtime economics"
          actions={
            <>
              <Button
                size="lg"
                render={<Link href="/pricing" />}
                nativeButton={false}
              >
                View pricing
              </Button>
              <Button
                size="lg"
                variant="outline"
                render={<a href="mailto:contact@kegryn.com" />}
                nativeButton={false}
              >
                Contact sales
              </Button>
            </>
          }
        />
        <p className="max-w-3xl text-muted-foreground">{comparison.overview}</p>
        <ComparisonTable comparison={comparison} />
      </Section>
      <Section title="Architecture and security" className="border-t">
        <SectionGrid sections={architectureAndSecurity} />
      </Section>
      <Section title="Telephony and deployment" className="border-t">
        <SectionGrid sections={telephonyAndDeployment} />
      </Section>
      <Section title="Runtime economics" className="border-t">
        <div className="flex flex-col gap-10">
          {competitorPricing.map((section) => (
            <section
              key={section.title}
              className="flex max-w-3xl flex-col gap-3"
            >
              <h3 className="text-heading font-medium">{section.title}</h3>
              <p className="leading-relaxed text-muted-foreground">
                {section.body}
              </p>
            </section>
          ))}
          <div className="border-t pt-10">
            <SectionGrid sections={kegrynEconomics} />
          </div>
        </div>
      </Section>
      <ComparisonSources sources={comparison.sources} />
    </main>
  );
}
