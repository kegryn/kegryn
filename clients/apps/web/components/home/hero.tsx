import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { Waveform } from "@/components/graphics/waveform";
import { EventLog } from "@/components/graphics/event-log";
import { Section } from "@/components/layout/section";

export function Hero() {
  return (
    <Section>
      <header className="flex max-w-4xl flex-col items-start gap-stack">
        <h1 className="text-display font-medium">
          Voice agents. Authorized by design.
        </h1>
        <p className="max-w-xl text-lg text-muted-foreground">
          The voice runtime for agents that take real actions. Your carrier,
          your models, your policies.
        </p>
        <div className="flex flex-wrap gap-3">
          <Button
            render={<a href="https://console.kegryn.com" />}
            nativeButton={false}
          >
            Get started
          </Button>
          <Button
            variant="outline"
            render={<Link href="/architecture" />}
            nativeButton={false}
          >
            Explore architecture
          </Button>
        </div>
      </header>
      <figure className="grid w-full gap-0 overflow-hidden rounded-xl border bg-card md:grid-cols-[3fr_2fr]">
        <div className="flex flex-col justify-center gap-5 p-6 md:p-12">
          <div className="flex items-center justify-between font-mono text-xs">
            <span>Voice session</span>
            <span className="text-signal">Active</span>
          </div>
          <Waveform />
          <div className="flex justify-between border-t pt-4 text-sm text-muted-foreground">
            <span>Call context</span>
            <span className="text-signal">Verified</span>
          </div>
        </div>
        <div className="flex flex-col justify-center gap-4 border-t p-6 md:border-t-0 md:border-l md:p-8">
          <h2 className="text-heading font-medium">Action decisions</h2>
          <EventLog />
        </div>
        <figcaption className="border-t px-6 py-3 text-xs text-muted-foreground md:col-span-2">
          Illustrative runtime session, not live telemetry.
        </figcaption>
      </figure>
    </Section>
  );
}
