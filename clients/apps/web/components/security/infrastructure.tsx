import { InfrastructureTopology } from "@/components/graphics/infrastructure-topology";
import { Section } from "@/components/layout/section";

export function Infrastructure() {
  return (
    <Section title="Infrastructure sovereignty" className="border-t">
      <div className="grid items-center gap-stack lg:grid-cols-2">
        <div className="flex flex-col gap-3">
          <h3 className="text-title font-medium">
            Your providers. Your infrastructure.
          </h3>
          <p className="text-muted-foreground">
            Bring your SIP carrier, models and S3-compatible audio storage (paid
            plans).
          </p>
          <p className="text-sm text-muted-foreground">
            Provider ownership alone does not guarantee data residency or
            compliance.
          </p>
        </div>
        <figure className="rounded-lg border bg-card p-5 md:p-8">
          <InfrastructureTopology />
          <figcaption className="text-center text-sm text-muted-foreground">
            Conceptual provider relationships
          </figcaption>
        </figure>
      </div>
    </Section>
  );
}
