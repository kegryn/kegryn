import { Section } from "@/components/layout/section";

const principles = [
  {
    title: "Zero trust",
    description:
      "Treat model output as a request, not as proof of authorization.",
  },
  {
    title: "Ephemeral identity",
    description:
      "Use short-lived credentials rather than standing agent-facing keys.",
  },
  {
    title: "Call-bound access",
    description: "Evaluate authorization in the context of an active call.",
  },
  {
    title: "Least privilege",
    description: "Scope access to the permitted task.",
  },
  {
    title: "Data protection",
    description:
      "Reduce unnecessary exposure of personally identifiable information.",
  },
  {
    title: "Auditability",
    description:
      "Make authorization decisions and runtime activity available for review.",
  },
];

export function SecurityPrinciples() {
  return (
    <Section
      title="Security principles"
      description="The design goals behind Kegryn's runtime and identity architecture."
      className="border-t"
    >
      <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        {principles.map((principle) => (
          <article
            key={principle.title}
            className="flex flex-col gap-3 rounded-lg border bg-card p-5"
          >
            <h3 className="text-heading font-medium">{principle.title}</h3>
            <p className="text-muted-foreground">{principle.description}</p>
          </article>
        ))}
      </div>
    </Section>
  );
}
