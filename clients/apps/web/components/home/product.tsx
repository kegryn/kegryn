import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { IdentityBoundary } from "@/components/graphics/identity-boundary";
import { InfrastructureTopology } from "@/components/graphics/infrastructure-topology";
import { Section } from "@/components/layout/section";

export function Product() {
  return (
    <Section className="border-t">
      <div className="grid items-center gap-stack md:grid-cols-2">
        <div className="flex flex-col items-start gap-4">
          <h2 className="text-title font-medium">
            The model proposes. Policy decides.
          </h2>
          <p className="text-muted-foreground">
            Authorize actions with call-bound, task-scoped identity.
          </p>
          <Button
            variant="outline"
            render={<Link href="/security" />}
            nativeButton={false}
          >
            Explore security
          </Button>
        </div>
        <div className="mx-auto w-full max-w-xs">
          <IdentityBoundary />
        </div>
      </div>
      <div className="grid items-center gap-stack border-t pt-10 md:grid-cols-2">
        <div className="mx-auto w-full max-w-sm md:order-first order-last">
          <InfrastructureTopology />
        </div>
        <div className="flex flex-col items-start gap-4">
          <h2 className="text-title font-medium">
            Your infrastructure stays yours.
          </h2>
          <p className="text-muted-foreground">
            Bring your SIP carrier, models and audio storage on eligible plans.
          </p>
          <Button
            variant="outline"
            render={<Link href="/architecture" />}
            nativeButton={false}
          >
            Explore architecture
          </Button>
        </div>
      </div>
    </Section>
  );
}
