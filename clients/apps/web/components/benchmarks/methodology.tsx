import { Section } from "@/components/layout/section";

const requirements = [
  {
    title: "Environment",
    description:
      "Record runtime version, region, compute allocation and network conditions.",
  },
  {
    title: "Workload",
    description:
      "Specify call duration, audio format, concurrency, provider configuration and sample size.",
  },
  {
    title: "Measurement boundaries",
    description:
      "Separate runtime processing from SIP transport and external model provider latency. Define the start and end of each measurement.",
  },
  {
    title: "Reporting",
    description:
      "Report latency percentiles, sample counts, failures, test dates and reproducible test configurations.",
  },
] as const;

export function Methodology() {
  return (
    <Section title="Planned methodology" className="border-t">
      <dl className="divide-y">
        {requirements.map(({ title, description }) => (
          <div key={title} className="grid gap-3 py-6 md:grid-cols-[1fr_2fr]">
            <dt className="text-heading font-medium">{title}</dt>
            <dd className="text-muted-foreground">{description}</dd>
          </div>
        ))}
      </dl>
    </Section>
  );
}
