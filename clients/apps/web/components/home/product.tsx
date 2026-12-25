import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { Section } from "@/components/layout/section";

export function Product() {
  return (
    <Section className="border-t">
      <div className="grid items-center gap-stack lg:grid-cols-[1fr_2fr]">
        <header className="flex flex-col items-start gap-4">
          <h2 className="text-title font-medium">
            From conversation to action.
          </h2>
          <p className="text-muted-foreground">
            Let voice agents interact with business systems while keeping
            authorization separate from model decisions.
          </p>
          <Button
            variant="outline"
            render={<Link href="/security" />}
            nativeButton={false}
          >
            Explore security
          </Button>
        </header>
        <figure className="flex flex-col gap-6 rounded-xl border bg-card p-5 md:p-8">
          <div className="flex items-center justify-between border-b pb-4 font-mono text-xs text-muted-foreground">
            <span>Customer support</span>
            <span className="text-signal">Example session</span>
          </div>
          <div className="flex max-w-[85%] flex-col gap-2">
            <span className="text-xs text-muted-foreground">Caller</span>
            <p className="rounded-lg bg-muted p-4">
              Can you check the status of my order?
            </p>
          </div>
          <div className="flex max-w-[85%] flex-col items-end gap-2 self-end">
            <span className="text-xs text-muted-foreground">Voice agent</span>
            <p className="rounded-lg border p-4">I can help with that.</p>
          </div>
          <div className="flex flex-col gap-3 rounded-lg border bg-background p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="font-mono text-sm">Order lookup</span>
              <span className="text-xs text-signal">Allowed</span>
            </div>
            <p className="text-sm text-muted-foreground">
              Call context verified. Task-scoped access issued.
            </p>
          </div>
          <figcaption className="text-xs text-muted-foreground">
            Illustrative conversation and action, not a built-in order
            integration.
          </figcaption>
        </figure>
      </div>
      <div className="grid gap-stack border-t pt-10 md:grid-cols-3">
        <div className="flex flex-col gap-2">
          <h3 className="text-heading font-medium">Your carrier.</h3>
          <p className="text-muted-foreground">
            Connect your SIP infrastructure.
          </p>
        </div>
        <div className="flex flex-col gap-2">
          <h3 className="text-heading font-medium">Your models.</h3>
          <p className="text-muted-foreground">Choose your model providers.</p>
        </div>
        <div className="flex flex-col gap-2">
          <h3 className="text-heading font-medium">Your storage.</h3>
          <p className="text-muted-foreground">
            Bring audio storage on paid plans.
          </p>
        </div>
      </div>
    </Section>
  );
}
