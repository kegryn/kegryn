import { AssetGallery } from "@/components/brand/asset-gallery";
import { brandVersion } from "@/lib/brand/tokens";
import { BrandLogo } from "@kegryn/ui/components/brand-logo";
import type { Metadata } from "next";
import { PageHeader } from "@/components/layout/page-header";
import { Section } from "@/components/layout/section";

export const metadata: Metadata = {
  openGraph: {
    images: [{ url: `/api/brand/og?page=brand&v=${brandVersion}`, width: 1200, height: 630 }],
  },
  twitter: {
    card: "summary_large_image",
    images: [`/api/brand/og?page=brand&v=${brandVersion}`],
  },
  title: "Brand",
  description:
    "Kegryn brand guidelines: wordmark, color palette, typography and usage.",
};

const colors = [
  {
    name: "Background",
    dark: "#09090b",
    light: "#fafafa",
    usage: "Page background",
  },
  {
    name: "Foreground",
    dark: "#fafafa",
    light: "#09090b",
    usage: "Primary text, headings and controls",
  },
  {
    name: "Card",
    dark: "#111113",
    light: "#ffffff",
    usage: "Panels, figures and code blocks",
  },
  {
    name: "Border",
    dark: "#27272a",
    light: "#e4e4e7",
    usage: "Dividers and outlines",
  },
  {
    name: "Muted foreground",
    dark: "#a1a1aa",
    light: "#52525b",
    usage: "Secondary text and labels",
  },
  {
    name: "Signal",
    dark: "#10b981",
    light: "#059669",
    usage: "Active states and status indicators",
  },
];

const themes = [
  { key: "dark", label: "Dark" },
  { key: "light", label: "Light" },
] as const;

const guidelines = [
  {
    title: "Wordmark",
    description:
      "Write the name as Kegryn, with a capital K and lowercase letters. Set it in Instrument Sans Semibold with tight tracking. Pair the wordmark with Passage, the geometric symbol for controlled access.",
  },
  {
    title: "Clear space",
    description:
      "Keep clear space around the wordmark of at least the height of the letter K. Do not place other marks, icons or text inside that space.",
  },
  {
    title: "Color",
    description:
      "Use the palette below for product and marketing surfaces, taking the dark or light value that matches the active theme. Reserve Signal green for status and active states, not for decoration or general emphasis.",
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
        <PageHeader
          title="Brand"
          description="Our visual identity and design language"
        />
      </Section>
      <Section title="Logo" className="border-t">
        <figure className="flex flex-col gap-4 rounded-xl border bg-card p-8 md:p-12">
          <div className="flex min-h-28 items-center justify-center">
            <BrandLogo className="text-4xl" />
          </div>
          <figcaption className="border-t pt-4 text-xs text-muted-foreground">
            Passage symbol paired with Instrument Sans Semibold.
          </figcaption>
        </figure>
        <div className="flex flex-wrap gap-3">
          <a
            href="/api/brand/symbol?theme=dark"
            download
            className="text-sm font-medium underline underline-offset-4"
          >
            Download light symbol
          </a>
          <a
            href="/api/brand/symbol?theme=light"
            download
            className="text-sm font-medium underline underline-offset-4"
          >
            Download dark symbol
          </a>
          <a href="/api/brand/logo?format=svg" download className="text-sm font-medium underline underline-offset-4">Download SVG logo</a>
          <a
            href="/api/brand/favicon"
            download
            className="text-sm font-medium underline underline-offset-4"
          >
            Download favicon
          </a>
        </div>
      </Section>
      <AssetGallery />
      <Section title="Color" className="border-t">
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {colors.map((color) => (
            <li
              key={color.name}
              className="flex min-w-0 flex-col gap-3 rounded-lg border bg-card p-4"
            >
              <h3 className="font-medium">{color.name}</h3>
              <div className="grid grid-cols-2 gap-3">
                {themes.map((theme) => (
                  <div key={theme.key} className="flex min-w-0 flex-col gap-2">
                    <span
                      aria-hidden="true"
                      className="h-16 w-full rounded-md border border-border"
                      style={{ backgroundColor: color[theme.key] }}
                    />
                    <div className="flex items-baseline justify-between gap-2 text-xs text-muted-foreground">
                      <span>{theme.label}</span>
                      <span className="font-mono">{color[theme.key]}</span>
                    </div>
                  </div>
                ))}
              </div>
              <p className="text-sm text-muted-foreground">{color.usage}</p>
            </li>
          ))}
        </ul>
        <p className="text-sm text-muted-foreground">
          Both themes share the same token names. Swatches show the dark and
          light value of each token.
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
