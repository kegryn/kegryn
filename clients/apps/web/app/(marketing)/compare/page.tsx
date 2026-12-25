import { brandVersion } from "@/lib/brand/tokens";
import type { Metadata } from "next";
import { ComparisonCard } from "@/components/compare/comparison-card";
import { PageHeader } from "@/components/layout/page-header";
import { Section } from "@/components/layout/section";
import { comparisons } from "@/lib/comparisons";

export const metadata: Metadata = {
  openGraph: {
    images: [{ url: `/api/brand/og?page=compare&v=${brandVersion}`, width: 1200, height: 630 }],
  },
  twitter: {
    card: "summary_large_image",
    images: [`/api/brand/og?page=compare&v=${brandVersion}`],
  },
  title: "Compare Voice Agent Runtimes",
  description:
    "Compare zero-trust authorization, infrastructure sovereignty and production telephony across Kegryn and other voice agent platforms.",
};

export default function Page() {
  return (
    <main>
      <Section>
        <PageHeader
          title="Compare voice runtimes"
          description="Find the right infrastructure for your voice agents"
        />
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
