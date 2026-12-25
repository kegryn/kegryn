import { brandVersion } from "@/lib/brand/tokens";
import type { Metadata } from "next";
import { PageHeader } from "@/components/layout/page-header";
import { Section } from "@/components/layout/section";
import { changelog } from "@/lib/changelog";

export const metadata: Metadata = {
  openGraph: {
    images: [{ url: `/api/brand/og?page=changelog&v=${brandVersion}`, width: 1200, height: 630 }],
  },
  twitter: {
    card: "summary_large_image",
    images: [`/api/brand/og?page=changelog&v=${brandVersion}`],
  },
  title: "Changelog",
  description: "Product and platform updates from Kegryn.",
};

export default function ChangelogPage() {
  return (
    <main>
      <Section>
        <PageHeader title="Changelog" description="What's new at Kegryn" />
      </Section>
      <Section className="border-t">
        <ol className="flex flex-col gap-8">
          {changelog.map((entry) => (
            <li
              key={`${entry.date}-${entry.title}`}
              className="flex flex-col gap-4 border-t pt-8 first:border-t-0 first:pt-0 md:grid md:grid-cols-[10rem_1fr] md:gap-8"
            >
              <time
                dateTime={entry.date}
                className="font-mono text-sm text-muted-foreground"
              >
                {entry.date}
              </time>
              <article className="flex min-w-0 flex-col gap-3">
                <h2 className="text-heading font-medium">{entry.title}</h2>
                <p className="leading-relaxed text-muted-foreground">
                  {entry.summary}
                </p>
                <ul className="flex list-disc flex-col gap-2 pl-5 text-sm text-muted-foreground">
                  {entry.changes.map((change) => (
                    <li key={change}>{change}</li>
                  ))}
                </ul>
              </article>
            </li>
          ))}
        </ol>
      </Section>
    </main>
  );
}
