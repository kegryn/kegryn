import { Section } from "@/components/layout/section";

const steps = [
  { title: "Action request", description: "The voice agent proposes a tool invocation." },
  { title: "Policy evaluation", description: "Evaluate the active call context and authorization policy." },
  { title: "Scoped identity", description: "Issue a short-lived, task-scoped credential for a permitted invocation." },
  { title: "Authorized action", description: "The receiving service validates the credential before granting access." },
];

export function Authorization() {
  return (
    <Section title="Call-bound authorization" description="Separate model inference from the decision to grant access." className="border-t">
      <ol className="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
        {steps.map((step, index) => (
          <li key={step.title} className="flex flex-col gap-3 rounded-lg border bg-card p-5">
            <span className="font-mono text-sm text-muted-foreground">0{index + 1}</span>
            <h3 className="text-heading font-medium">{step.title}</h3>
            <p className="text-sm text-muted-foreground">{step.description}</p>
          </li>
        ))}
      </ol>
      <p className="text-sm text-muted-foreground">Conceptual authorization flow. Requests that do not satisfy policy should not receive credentials.</p>
    </Section>
  );
}
