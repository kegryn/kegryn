import { BrandFlow } from "@/components/graphics/brand-flow";
import { Section } from "@/components/layout/section";

export function AboutHero() {
  return (
    <Section>
      <header className="grid items-center gap-stack lg:grid-cols-2">
        <div className="flex flex-col gap-4">
          <p className="text-sm text-muted-foreground">About Kegryn</p>
          <h1 className="text-display font-medium">
            Building infrastructure for the autonomous era.
          </h1>
          <p className="text-lg text-muted-foreground">
            Carrier-grade runtime &amp; zero-trust identity for deploying
            autonomous voice agents.
          </p>
        </div>
        <div className="overflow-hidden bg-card">
          <BrandFlow />
        </div>
      </header>
    </Section>
  );
}
