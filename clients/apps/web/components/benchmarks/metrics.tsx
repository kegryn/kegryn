import { Section } from "@/components/layout/section";

const metrics = [
  { name: "Call setup", measure: "Connection latency and success rate" },
  { name: "Voice response", measure: "End-to-end response latency" },
  {
    name: "Audio processing",
    measure: "Voice activity detection and interruption latency",
  },
  {
    name: "Authorization",
    measure: "Policy evaluation and scoped token issuance latency",
  },
  {
    name: "Concurrency",
    measure: "Sustained sessions and resource utilization",
  },
  {
    name: "Reliability",
    measure: "Session failure rate and recovery behavior",
  },
  { name: "Economics", measure: "Cost per minute for a defined workload" },
] as const;

export function Metrics() {
  return (
    <Section title="Measurement scope" className="border-t">
      <dl className="divide-y border-y">
        {metrics.map(({ name, measure }) => (
          <div key={name} className="grid gap-2 py-5 md:grid-cols-[1fr_2fr]">
            <dt className="font-medium">{name}</dt>
            <dd className="text-muted-foreground">{measure}</dd>
          </div>
        ))}
      </dl>
    </Section>
  );
}
