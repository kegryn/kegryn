import type { Metadata } from "next";
import { Section } from "@/components/layout/section";

export const metadata: Metadata = {
  title: "Brand",
  description:
    "Kegryn brand guidelines: wordmark, color palette, typography and usage.",
};

const colors = [
  {
    name: "Background",
    hex: "#09090b",
    usage: "Page background in the default dark theme",
  },
  {
    name: "Foreground",
    hex: "#fafafa",
    usage: "Primary text, headings and controls",
  },
  {
    name: "Card",
    hex: "#111113",
    usage: "Panels, figures and code blocks",
  },
  {
    name: "Border",
    hex: "#27272a",
    usage: "Dividers and outlines",
  },
  {
    name: "Muted foreground",
    hex: "#a1a1aa",
    usage: "Secondary text and labels",
  },
  {
    name: "Signal",
    hex: "#10b981",
    usage: "Active states and status indicators",
  },
];

const guidelines = [
  {
    title: "Wordmark",
    description:
      "Write the name as Kegryn, with a capital K and lowercase letters. Set it in Instrument Sans Semibold with tight tracking. The current identity uses a text wordmark only.",
  },
  {
    title: "Clear space",
    description:
      "Keep clear space around the wordmark of at least the height of the letter K. Do not place other marks, icons or text inside that space.",
  },
  {
    title: "Color",
    description:
      "Use the palette below for product and marketing surfaces. Reserve Signal green for status and active states, not for decoration or general emphasis.",
  },
  {
    title: "Third-party marks",
    description:
      "Provider logos identify integrations only. Do not combine them with the Kegryn wordmark or present them as endorsements.",
  },
];

export default function BrandPage() {
  return (
    <main>
      <Section>
        <header className="flex max-w-3xl flex-col gap-stack">
          <h1 className="text-display font-medium">Kegryn brand.</h1>
          <p className="text-lg text-muted-foreground">
            Wordmark, color and typography guidance for Kegryn surfaces.
          </p>
        </header>
      </Section>
      <Section title="Wordmark" className="border-t">
        <figure className="flex flex-col gap-4 rounded-xl border bg-card p-8 md:p-12">
          <div className="flex min-h-28 items-center justify-center">
            <span className="text-4xl font-semibold tracking-tight">
              Kegryn
            </span>
          </div>
          <figcaption className="border-t pt-4 text-xs text-muted-foreground">
            Text wordmark in Instrument Sans Semibold with tight tracking.
          </figcaption>
        </figure>
        <div className="flex flex-wrap gap-3">
          <a
            href="/favicon.ico"
            download
            className="text-sm font-medium underline underline-offset-4"
          >
            Download favicon
          </a>
        </div>
      </Section>
      <Section title="Color" className="border-t">
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {colors.map((color) => (
            <li
              key={color.name}
              className="flex min-w-0 flex-col gap-3 rounded-lg border bg-card p-4"
            >
              <span
                aria-hidden="true"
                className="h-16 w-full rounded-md border border-border"
                style={{ backgroundColor: color.hex }}
              />
              <div className="flex items-baseline justify-between gap-3">
                <h3 className="font-medium">{color.name}</h3>
                <span className="font-mono text-xs text-muted-foreground">
                  {color.hex}
                </span>
              </div>
              <p className="text-sm text-muted-foreground">{color.usage}</p>
            </li>
          ))}
        </ul>
        <p className="text-sm text-muted-foreground">
          The light theme uses a #fafafa background and #09090b foreground. Both
          themes share the same token names.
        </p>
      </Section>
      <Section title="Typography" className="border-t">
        <dl className="grid gap-4 md:grid-cols-2">
          <div className="flex flex-col gap-3 rounded-lg border bg-card p-5">
            <dt className="font-mono text-xs text-muted-foreground">
              Instrument Sans Variable
            </dt>
            <dd className="flex flex-col gap-2">
              <p className="text-heading font-medium">
                Voice agents. Authorized by design.
              </p>
              <p className="text-muted-foreground">
                Used for display text, headings and interface copy.
              </p>
            </dd>
          </div>
          <div className="flex flex-col gap-3 rounded-lg border bg-card p-5">
            <dt className="font-mono text-xs text-muted-foreground">
              JetBrains Mono Variable
            </dt>
            <dd className="flex flex-col gap-2">
              <p className="font-mono text-heading">token · 1–9s TTL</p>
              <p className="text-muted-foreground">
                Used for code, identifiers and data labels.
              </p>
            </dd>
          </div>
        </dl>
      </Section>
      <Section title="Guidelines" className="border-t">
        <div className="grid gap-stack md:grid-cols-2">
          {guidelines.map((guideline) => (
            <article key={guideline.title} className="flex flex-col gap-3">
              <h3 className="text-heading font-medium">{guideline.title}</h3>
              <p className="leading-relaxed text-muted-foreground">
                {guideline.description}
              </p>
            </article>
          ))}
        </div>
      </Section>
    </main>
  );
}
