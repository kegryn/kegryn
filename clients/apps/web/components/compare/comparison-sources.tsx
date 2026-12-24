import { Section } from "@/components/layout/section";

export function ComparisonSources({ sources }: { sources: string[] }) {
  return (
    <Section title="Sources" compact className="border-t">
      <p className="text-sm text-muted-foreground">
        Competitor references are provided for verification. Pricing and
        capabilities may change. Kegryn figures follow its published pricing
        model; implementation has not been independently audited.
      </p>
      <ul className="flex flex-col gap-2 text-sm">
        {sources.map((source) => (
          <li key={source}>
            <a
              href={source}
              className="wrap-break-word underline underline-offset-4"
            >
              {source}
            </a>
          </li>
        ))}
      </ul>
    </Section>
  );
}
