import { Section } from "@/components/layout/section";
import { comparisonFeatures, pricingTiers } from "@/lib/pricing";

export function PricingComparison() {
  return (
    <Section title="Compare plans" className="border-t">
      <div className="min-w-0 overflow-x-auto rounded-lg border">
        <table className="w-full min-w-[48rem] text-left text-sm">
          <thead>
            <tr>
              <th scope="col" className="p-4">
                Feature
              </th>
              {pricingTiers.map((tier) => (
                <th scope="col" key={tier.name} className="p-4">
                  {tier.name}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {[
              [
                "Monthly usage credit",
                ...pricingTiers.map((tier) =>
                  tier.monthlyCredit === null
                    ? "Contracted"
                    : tier.monthlyCredit === 0
                      ? "None"
                      : `${tier.monthlyCredit}`,
                ),
              ],
              [
                "Included concurrent sessions",
                ...pricingTiers.map(({ concurrency }) =>
                  concurrency.dedicated
                    ? "250+ dedicated"
                    : String(concurrency.included),
                ),
              ],
              [
                "Additional sessions",
                ...pricingTiers.map(({ concurrency }) =>
                  concurrency.additional === null
                    ? "Custom"
                    : concurrency.additional === 0
                      ? "Not available"
                      : `Up to ${concurrency.additional}`,
                ),
              ],
              [
                "Additional session price",
                ...pricingTiers.map(({ concurrency }) =>
                  concurrency.additionalPrice === null
                    ? concurrency.dedicated
                      ? "Custom"
                      : "Not available"
                    : `${concurrency.additionalPrice}/mo`,
                ),
              ],
              [
                "Total session capacity",
                ...pricingTiers.map(({ concurrency }) =>
                  concurrency.additional === null
                    ? "Custom"
                    : String(concurrency.included + concurrency.additional),
                ),
              ],
            ].map(([label, ...values]) => (
              <tr key={label} className="border-t">
                <th scope="row" className="p-4 font-medium">
                  {label}
                </th>
                {values.map((value, index) => (
                  <td
                    key={pricingTiers[index].name}
                    className="p-4 align-top text-muted-foreground"
                  >
                    {value}
                  </td>
                ))}
              </tr>
            ))}
            {comparisonFeatures.map((feature) => (
              <tr key={feature} className="border-t">
                <th scope="row" className="p-4 font-medium">
                  {feature}
                </th>
                {pricingTiers.map((tier) => (
                  <td
                    key={tier.name}
                    className="p-4 align-top text-muted-foreground"
                  >
                    {tier.details[feature]}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Section>
  );
}
