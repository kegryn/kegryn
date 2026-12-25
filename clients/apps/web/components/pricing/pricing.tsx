import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { Section } from "@/components/layout/section";
import { pricingTiers } from "@/lib/pricing";
import { PricingTier } from "./pricing-tier";

export function Pricing() {
  return (
    <Section>
      <header className="mx-auto flex max-w-3xl flex-col items-center gap-stack text-center">
        <h1 className="text-display font-medium">
          Predictable platform pricing.
        </h1>
        <p className="text-lg text-muted-foreground">
          Transparent platform pricing. Bring your own infrastructure and pay
          for what you use.
        </p>
        <div className="flex flex-wrap justify-center gap-3">
          <Button
            render={<Link href="https://console.kegryn.com" />}
            nativeButton={false}
          >
            Get started
          </Button>
          <Button
            variant="outline"
            render={<a href="mailto:contact@kegryn.com" />}
            nativeButton={false}
          >
            Contact sales
          </Button>
        </div>
      </header>
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {pricingTiers.map((tier) => (
          <PricingTier key={tier.name} tier={tier} />
        ))}
      </div>
    </Section>
  );
}
