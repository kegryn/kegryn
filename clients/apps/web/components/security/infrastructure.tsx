import { Section } from "@/components/layout/section";

const layers = [
  {
    title: "Bring your own carrier",
    description:
      "Connect your own SIP carrier and retain your carrier relationship.",
  },
  {
    title: "Bring your own models",
    description:
      "Choose your model providers and manage their credentials and data policies.",
  },
  {
    title: "Bring your own storage",
    description: "Use your own S3-compatible audio storage on paid plans.",
  },
];

export function Infrastructure() {
  return (
    <Section
      title="Infrastructure sovereignty"
      description="Separate the runtime from your carrier, model and storage providers."
      className="border-t"
    >
      <div className="grid gap-stack md:grid-cols-3">
        {layers.map((layer) => (
          <article key={layer.title} className="flex flex-col gap-3">
            <h3 className="text-heading font-medium">{layer.title}</h3>
            <p className="text-muted-foreground">{layer.description}</p>
          </article>
        ))}
      </div>
      <p className="text-sm text-muted-foreground">
        Provider ownership does not by itself guarantee data residency or
        regulatory compliance.
      </p>
    </Section>
  );
}
