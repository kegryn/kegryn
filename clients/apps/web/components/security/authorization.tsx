import { AuthorizationFlow } from "@/components/graphics/authorization-flow";
import { EventLog } from "@/components/graphics/event-log";
import { Section } from "@/components/layout/section";

export function Authorization() {
  return (
    <Section
      title="Call-bound authorization"
      description="The model proposes. Policy decides."
      className="border-t"
    >
      <div className="grid gap-stack lg:grid-cols-2">
        <figure className="flex flex-col justify-center rounded-lg border bg-card p-5 md:p-8">
          <div className="mx-auto w-full max-w-md">
            <AuthorizationFlow />
          </div>
          <figcaption className="text-center text-sm text-muted-foreground">
            Conceptual authorization flow
          </figcaption>
        </figure>
        <div className="flex flex-col justify-center gap-stack rounded-lg border bg-card p-5 md:p-8">
          <h3 className="text-heading font-medium">
            Every action has a decision.
          </h3>
          <EventLog />
        </div>
      </div>
    </Section>
  );
}
