import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import type { ComponentType } from "react";
import { Documentation } from "@/components/graphics/documentation";
import { IdentityBoundary } from "@/components/graphics/identity-boundary";
import { InfrastructureTopology } from "@/components/graphics/infrastructure-topology";
import { Waveform } from "@/components/graphics/waveform";
import { Section } from "./section";

type Destination = {
  title: string;
  href: string;
  Graphic: ComponentType;
};

const destinations: Destination[] = [
  { title: "Homepage", href: "/", Graphic: Waveform },
  {
    title: "Architecture",
    href: "/architecture",
    Graphic: InfrastructureTopology,
  },
  { title: "Security", href: "/security", Graphic: IdentityBoundary },
  { title: "Documentation", href: "/docs", Graphic: Documentation },
];

function DestinationCard({ title, href, Graphic }: Destination) {
  return (
    <Link
      href={href}
      className="flex min-w-0 flex-col justify-between gap-6 rounded-lg border bg-card p-5 transition-colors hover:bg-accent md:p-6"
    >
      <div
        aria-hidden="true"
        className="flex aspect-square items-center justify-center"
      >
        <Graphic />
      </div>
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-lg font-medium">{title}</h2>
        <svg
          aria-hidden="true"
          viewBox="0 0 16 16"
          className="size-4 shrink-0"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.5"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <path d="M4 12 12 4M5 4h7v7" />
        </svg>
      </div>
    </Link>
  );
}

export function NotFound() {
  return (
    <main>
      <Section>
        <header className="grid gap-stack lg:grid-cols-2">
          <p className="font-mono text-heading text-muted-foreground">404</p>
          <div className="flex flex-col items-start gap-4">
            <h1 className="text-title font-medium">Page not found.</h1>
            <p className="text-muted-foreground">
              The requested page does not exist or has moved.
            </p>
            <Button render={<Link href="/" />} nativeButton={false}>
              Back to homepage
            </Button>
          </div>
        </header>
        <nav
          aria-label="Explore Kegryn"
          className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4"
        >
          {destinations.map((destination) => (
            <DestinationCard key={destination.href} {...destination} />
          ))}
        </nav>
      </Section>
    </main>
  );
}
