import type { Metadata } from "next";
import { ComparisonCard } from "@/components/compare/comparison-card";
import { Section } from "@/components/layout/section";
import { comparisons } from "@/lib/comparisons";

export const metadata: Metadata = {
  title: "Compare Voice Agent Runtimes",
  description:
    "Compare zero-trust authorization, infrastructure sovereignty and production telephony across Kegryn and other voice agent platforms.",
};

export default function Page() {
  return (
    <main>
      <Section>
        <header className="flex max-w-3xl flex-col gap-stack">
          <h1 className="text-display font-medium">
            Compare voice agent runtimes.
          </h1>
          <p className="text-lg text-muted-foreground">
            Evaluate architecture, authorization, infrastructure ownership and
            runtime economics for action-taking voice agents.
          </p>
        </header>
      </Section>
      {(
        [
          { category: "managed", title: "Managed voice AI platforms" },
          { category: "framework", title: "Infrastructure and frameworks" },
        ] as const
      ).map(({ category, title }) => (
        <Section key={category} title={title} className="border-t">
          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {Object.entries(comparisons)
              .filter(([, comparison]) => comparison.category === category)
              .map(([slug, comparison]) => (
                <ComparisonCard
                  key={slug}
                  slug={slug}
                  comparison={comparison}
                />
              ))}
          </div>
        </Section>
      ))}
    </main>
  );
}
