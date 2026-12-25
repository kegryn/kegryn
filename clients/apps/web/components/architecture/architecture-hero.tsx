import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { InfrastructureTopology } from "@/components/graphics/infrastructure-topology";
import { Section } from "@/components/layout/section";

export function ArchitectureHero() {
  return (
    <Section>
      <div className="grid items-center gap-stack lg:grid-cols-2">
        <header className="flex flex-col gap-stack">
          <h1 className="text-display font-medium">
            Your infrastructure. One runtime.
          </h1>
          <p className="text-lg text-muted-foreground">
            Connect voice, intelligence and business systems through a separate
            authorization boundary.
          </p>
          <div className="flex flex-wrap gap-3">
            <Button render={<Link href="/docs" />} nativeButton={false}>
              Documentation
            </Button>
            <Button
              variant="outline"
              render={<Link href="/security" />}
              nativeButton={false}
            >
              Explore security
            </Button>
          </div>
        </header>
        <figure className="rounded-lg border bg-card p-5 md:p-8">
          <InfrastructureTopology />
          <figcaption className="text-center text-sm text-muted-foreground">
            Conceptual integration topology
          </figcaption>
        </figure>
      </div>
    </Section>
  );
}
