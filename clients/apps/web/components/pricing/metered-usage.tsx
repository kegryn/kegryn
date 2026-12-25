import { Section } from "@/components/layout/section";
import { meteredRates } from "@/lib/pricing";

export function MeteredUsage() {
  return (
    <Section
      title="Metered usage"
      description="Standard rates for Sandbox, Core and Shield. Sovereign uses contracted volume rates."
      className="border-t"
    >
      <dl className="grid gap-stack md:grid-cols-3">
        {[
          ["Runtime audio / proxy", meteredRates.runtime],
          ["Ephemeral token minting", meteredRates.token],
          ["Concurrent session add-ons", meteredRates.concurrency],
        ].map(([label, rate]) => (
          <div key={label} className="flex flex-col gap-2 border-t pt-4">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="text-title font-medium tabular-nums">{rate}</dd>
          </div>
        ))}
      </dl>
      <ul className="flex flex-col gap-3 text-sm text-muted-foreground">
        <li>Sandbox concurrency is intended for testing.</li>
        <li>Tokens are minted on verified tool invocations.</li>
        <li>
          Concurrency add-ons apply to Core (25 total sessions maximum) and
          Shield (up to 250 additional sessions).
        </li>
        <li>
          Monthly usage credits reset each billing cycle and do not roll over.
        </li>
        <li>
          Minimum prepaid wallet top-up: {meteredRates.minimumTopUp} for
          standard plans.
        </li>
        <li>Billing and applicable buyer taxes/VAT are handled by Paddle.</li>
      </ul>
    </Section>
  );
}
