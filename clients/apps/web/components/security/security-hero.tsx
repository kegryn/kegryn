import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { IdentityBoundary } from "@/components/graphics/identity-boundary";
import { PageHeader } from "@/components/layout/page-header";
import { Section } from "@/components/layout/section";

export function SecurityHero() {
  return (
    <Section>
      <div className="grid items-center gap-stack lg:grid-cols-[3fr_2fr]">
        <PageHeader
          title="Trust the policy, not the model"
          description="Zero-trust identity for autonomous voice agents"
          actions={
            <>
              <Button
                size="lg"
                render={<Link href="/architecture" />}
                nativeButton={false}
              >
                Explore architecture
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
        <div className="mx-auto w-full max-w-sm">
          <IdentityBoundary />
        </div>
      </div>
    </Section>
  );
}
