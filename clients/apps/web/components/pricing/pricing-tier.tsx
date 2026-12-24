import type { PricingTier as Tier } from "@/lib/pricing";

export function PricingTier({ tier }: { tier: Tier }) {
  return (
    <article className="flex min-w-0 flex-col gap-4 rounded-lg border bg-card p-5">
      <header className="flex flex-col gap-2">
        <h2 className="text-heading font-medium">{tier.name}</h2>
        <p className="text-sm text-muted-foreground">{tier.description}</p>
      </header>
      <p className="flex flex-wrap items-baseline gap-1">
        <span className="text-title font-medium tabular-nums">{tier.price}</span>
        {tier.period && <span className="text-muted-foreground">{tier.period}</span>}
      </p>
      {tier.name === "Sovereign" && <p className="text-sm text-muted-foreground">$2,500+/mo commit</p>}
      <p className="text-sm text-muted-foreground">
        Usage credit: {tier.details["Included usage credit"]}
      </p>
      <ul className="mt-auto flex flex-col gap-3 border-t pt-5 text-sm">
        <li>{tier.details["Concurrent live sessions"]} concurrent sessions</li>
        <li>Team seats: {tier.details["Team seats"]}</li>
        <li>{tier.details["Log retention"]} log retention</li>
        <li>Support: {tier.details.Support}</li>
      </ul>
    </article>
  );
}
