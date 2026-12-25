import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { InfrastructureTopology } from "@/components/graphics/infrastructure-topology";
import { PageHeader } from "@/components/layout/page-header";
import { Section } from "@/components/layout/section";

export function ArchitectureHero() {
  return (
    <Section>
      <div className="flex flex-col gap-stack">
        <PageHeader
          title="Your infrastructure"
          description="Connect telephony, intelligence and business systems"
          actions={
            <>
              <Button
                size="lg"
                render={<Link href="/docs" />}
                nativeButton={false}
              >
                Documentation
              </Button>
              <Button
                size="lg"
                variant="outline"
                render={<Link href="/security" />}
                nativeButton={false}
              >
                Explore security
              </Button>
            </>
          }
        />
        <figure className="rounded-lg border bg-card p-5 md:p-8">
          <div className="mx-auto w-full max-w-xl">
            <InfrastructureTopology />
          </div>
          <figcaption className="text-center text-sm text-muted-foreground">
            Conceptual integration topology
          </figcaption>
        </figure>
      </div>
    </Section>
  );
}
