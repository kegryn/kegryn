import { Section } from "@/components/layout/section";

export function BrandHero() {
  return (
    <Section>
      <header className="flex max-w-3xl flex-col gap-stack">
        <p className="font-mono text-sm text-muted-foreground">
          Brand resources
        </p>
        <h1 className="text-display font-medium">Kegryn brand.</h1>
        <p className="text-lg text-muted-foreground">
          Our visual identity, design language and brand usage guidelines.
        </p>
      </header>
    </Section>
  );
}
