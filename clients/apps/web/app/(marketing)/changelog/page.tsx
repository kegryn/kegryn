import type { Metadata } from "next";
import { Section } from "@/components/layout/section";
import { changelog } from "@/lib/changelog";

export const metadata: Metadata = {
  title: "Changelog",
  description: "Product and platform updates from Kegryn.",
};

export default function ChangelogPage() {
  return (
    <main>
      <Section>
        <header className="flex max-w-3xl flex-col gap-stack">
          <h1 className="text-display font-medium">Changelog.</h1>
          <p className="text-lg text-muted-foreground">
            Product and platform updates from Kegryn.
          </p>
        </header>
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
