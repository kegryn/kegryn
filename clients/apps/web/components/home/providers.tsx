import { ProviderLogos } from "@/components/graphics/provider-logos";
import { Section } from "@/components/layout/section";

export function Providers() {
  return (
    <Section compact className="border-t">
      <h2 className="text-center text-sm text-muted-foreground">
        Connect your preferred model providers
      </h2>
      <ProviderLogos />
      <p className="text-center text-xs text-muted-foreground">
        Available runtime adapters. Capabilities vary by provider.
      </p>
    </Section>
  );
}
