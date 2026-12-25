import { AuthorizationFlow } from "@/components/graphics/authorization-flow";
import { TokenLifecycle } from "@/components/graphics/token-lifecycle";
import { Section } from "@/components/layout/section";

export function Authorization() {
  return (
    <Section title="Action authorization" description="Separate what the model requests from what it is permitted to do." className="border-t">
      <div className="grid gap-stack md:grid-cols-2">
        <figure className="flex flex-col gap-3 rounded-lg border bg-card p-5">
          <div className="mx-auto w-full max-w-sm"><AuthorizationFlow /></div>
          <figcaption className="text-muted-foreground">Conceptual policy decision flow.</figcaption>
        </figure>
        <figure className="flex flex-col justify-center gap-3 rounded-lg border bg-card p-5">
          <TokenLifecycle />
          <figcaption>
            <h3 className="text-heading font-medium">Task-scoped identity</h3>
            <p className="text-muted-foreground">Short-lived credentials for permitted actions.</p>
          </figcaption>
        </figure>
      </div>
    </Section>
  );
}
