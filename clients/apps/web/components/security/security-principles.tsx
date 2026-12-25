import { IdentityBoundary } from "@/components/graphics/identity-boundary";
import { TokenLifecycle } from "@/components/graphics/token-lifecycle";
import { Section } from "@/components/layout/section";

export function SecurityPrinciples() {
  return (
    <Section
      title="Security principles"
      description="Designed for least privilege and call-bound access."
      className="border-t"
    >
      <div className="grid gap-stack md:grid-cols-2">
        <figure className="flex flex-col gap-3 rounded-lg border bg-card p-5">
          <div className="mx-auto w-full max-w-xs">
            <IdentityBoundary />
          </div>
          <figcaption>
            <h3 className="text-heading font-medium">
              Zero standing agent credentials.
            </h3>
            <p className="text-muted-foreground">
              Scope identity to the permitted task.
            </p>
          </figcaption>
        </figure>
        <figure className="flex flex-col gap-3 rounded-lg border bg-card p-5">
          <div className="flex flex-1 items-center">
            <TokenLifecycle />
          </div>
          <figcaption>
            <h3 className="text-heading font-medium">Ephemeral by design.</h3>
            <p className="text-muted-foreground">
              Short-lived access instead of persistent agent keys.
            </p>
          </figcaption>
        </figure>
      </div>
    </Section>
  );
}
