import { Chapter } from "@/components/layout/chapter";

const principles = [
  {
    title: "Trust by design",
    description: "Separate model decisions from the authority to act.",
  },
  {
    title: "Infrastructure sovereignty",
    description:
      "Keep carrier and model choices with customers, with customer-owned audio storage on paid plans.",
  },
  {
    title: "Developer experience",
    description:
      "Make complex telephony and authorization workflows easier to integrate.",
  },
  {
    title: "Design with intention",
    description:
      "Favor clear interfaces, explicit boundaries and transparent pricing.",
  },
] as const;

export function Principles() {
  return (
    <Chapter index="02" name="Principles" title="What guides our engineering.">
      <ol className="divide-y">
        {principles.map(({ title, description }, index) => (
          <li key={title} className="grid gap-3 py-6 md:grid-cols-2">
            <div className="flex items-baseline gap-4">
              <span className="font-mono text-sm text-muted-foreground">
                {String(index + 1).padStart(2, "0")}
              </span>
              <h3 className="text-heading font-medium">{title}</h3>
            </div>
            <p className="text-muted-foreground">{description}</p>
          </li>
        ))}
      </ol>
    </Chapter>
  );
}
