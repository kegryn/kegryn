import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { PageHeader } from "@/components/layout/page-header";
import { Section } from "@/components/layout/section";
import { pricingTiers } from "@/lib/pricing";
import { PricingTier } from "./pricing-tier";

export function Pricing() {
  return (
    <Section>
      <PageHeader
        title="Transparent pricing"
        description="Pay for the infrastructure you use"
        actions={
          <>
            <Button
              size="lg"
              render={<Link href="https://console.kegryn.com" />}
              nativeButton={false}
            >
              Get started
            </Button>
            <Button
              size="lg"
              variant="outline"
              render={<a href="mailto:contact@kegryn.com" />}
              nativeButton={false}
            >
              Contact sales
            </Button>
          </>
        }
      />
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {pricingTiers.map((tier) => (
          <PricingTier key={tier.name} tier={tier} />
        ))}
      </div>
    </Section>
  );
}
