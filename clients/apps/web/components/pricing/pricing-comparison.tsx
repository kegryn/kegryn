import { Section } from "@/components/layout/section";
import { comparisonFeatures, pricingTiers } from "@/lib/pricing";

export function PricingComparison() {
  return (
    <Section title="Compare plans" className="border-t">
      <div className="min-w-0 overflow-x-auto rounded-lg border">
        <table className="w-full min-w-[48rem] text-left text-sm">
          <thead>
            <tr>
              <th scope="col" className="p-4">Feature</th>
              {pricingTiers.map((tier) => <th scope="col" key={tier.name} className="p-4">{tier.name}</th>)}
            </tr>
          </thead>
          <tbody>
            {comparisonFeatures.map((feature) => (
              <tr key={feature} className="border-t">
                <th scope="row" className="p-4 font-medium">{feature}</th>
                {pricingTiers.map((tier) => <td key={tier.name} className="p-4 align-top text-muted-foreground">{tier.details[feature]}</td>)}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Section>
  );
}
