import { BrandFlow } from "@/components/graphics/brand-flow";
import { PageHeader } from "@/components/layout/page-header";
import { Section } from "@/components/layout/section";

export function AboutHero() {
  return (
    <Section>
      <div className="grid items-center gap-stack lg:grid-cols-2">
        <PageHeader
          title="About Kegryn"
          description="Building infrastructure for the autonomous era"
        />
        <div className="overflow-hidden bg-card">
          <BrandFlow />
        </div>
      </div>
    </Section>
  );
}
