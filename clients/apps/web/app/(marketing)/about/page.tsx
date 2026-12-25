import { Button } from "@kegryn/ui/components/button";
import type { Metadata } from "next";
import Link from "next/link";
import { Section } from "@/components/layout/section";

export const metadata: Metadata = {
  title: "About",
  description:
    "Learn about Kegryn's voice runtime and zero-trust authorization layer for autonomous voice agents.",
};

const pillars = [
  {
    title: "Voice runtime",
    description:
      "A carrier-grade runtime for live voice sessions, with telephony-native voice activity detection and adapters for model providers.",
    href: "/architecture",
    linkLabel: "Explore architecture",
  },
  {
    title: "Authorization boundary",
    description:
      "Kegryn verifies call context and policy before it issues short-lived, task-scoped tokens for tool invocations.",
    href: "/security",
    linkLabel: "Explore security",
  },
  {
    title: "Provider ownership",
    description:
      "Connect your own SIP carrier, choose your model providers, and use your own S3-compatible audio storage on paid plans.",
    href: "/pricing",
    linkLabel: "View pricing",
  },
];

const principles = [
  {
    title: "The model proposes. Policy decides.",
    description:
      "A model can suggest an action without holding the authority to approve it. Authorization is a separate decision, bound to the active call.",
  },
  {
    title: "You own the infrastructure.",
    description:
      "Carrier, model and storage choices stay with the customer. This gives teams control over their stack and their provider agreements.",
  },
  {
    title: "Privacy is explicit.",
    description:
      "Published plans include always-on PII redaction and telephony-native voice activity detection. Redaction is not the same as zero retention.",
  },
  {
    title: "Pricing is transparent.",
    description:
      "A flat platform fee, included usage credit and published metered rates for runtime minutes and token minting. External provider costs stay separate.",
  },
];

export default function AboutPage() {
  return (
    <main>
      <Section>
        <header className="flex max-w-3xl flex-col gap-stack">
          <h1 className="text-display font-medium">
            Infrastructure for voice agents that take real actions.
          </h1>
          <p className="text-lg text-muted-foreground">
            Kegryn is a carrier-grade runtime and zero-trust authorization layer
            for autonomous voice agents. We keep model decisions separate from
            the authority to act.
          </p>
          <div className="flex flex-wrap gap-3">
            <Button render={<Link href="/architecture" />} nativeButton={false}>
              Explore architecture
            </Button>
            <Button
              variant="outline"
              render={<a href="mailto:contact@kegryn.com" />}
              nativeButton={false}
            >
              Contact us
            </Button>
          </div>
        </header>
      </Section>
      <Section title="What we build" className="border-t">
        <div className="grid gap-4 md:grid-cols-3">
          {pillars.map((pillar) => (
            <article
              key={pillar.title}
              className="flex min-w-0 flex-col gap-3 rounded-lg border bg-card p-5"
            >
              <h3 className="text-heading font-medium">{pillar.title}</h3>
              <p className="leading-relaxed text-muted-foreground">
                {pillar.description}
              </p>
              <Link
                href={pillar.href}
                className="mt-auto text-sm font-medium underline underline-offset-4"
              >
                {pillar.linkLabel} →
              </Link>
            </article>
          ))}
        </div>
      </Section>
      <Section title="How we build" className="border-t">
        <div className="grid gap-stack md:grid-cols-2">
          {principles.map((principle) => (
            <article key={principle.title} className="flex flex-col gap-3">
              <h3 className="text-heading font-medium">{principle.title}</h3>
              <p className="leading-relaxed text-muted-foreground">
                {principle.description}
              </p>
            </article>
          ))}
        </div>
      </Section>
      <Section className="items-center border-t text-center">
        <h2 className="text-title font-medium">Work with us.</h2>
        <div className="flex flex-wrap justify-center gap-3">
          <Button
            render={<a href="mailto:contact@kegryn.com" />}
            nativeButton={false}
          >
            Contact us
          </Button>
          <Button
            variant="outline"
            render={<Link href="/pricing" />}
            nativeButton={false}
          >
            View pricing
          </Button>
        </div>
      </Section>
    </main>
  );
}
