import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { IdentityBoundary } from "@/components/graphics/identity-boundary";
import { Section } from "@/components/layout/section";

export function SecurityHero() {
  return (
    <Section>
      <div className="grid items-center gap-stack lg:grid-cols-[3fr_2fr]">
        <header className="flex max-w-3xl flex-col gap-stack">
          <h1 className="text-display font-medium">
            Trust the policy, not the model.
          </h1>
          <p className="text-lg text-muted-foreground">
            Zero-trust authorization for autonomous voice agents interacting
            with sensitive APIs and business systems.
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
              Contact sales
            </Button>
          </div>
        </header>
        <div className="mx-auto w-full max-w-sm">
          <IdentityBoundary />
        </div>
      </div>
    </Section>
  );
}
