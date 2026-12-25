import { brandVersion } from "@/lib/brand/tokens";
import type { Metadata } from "next";
import { ArchitectureHero } from "@/components/architecture/architecture-hero";
import { Integration } from "@/components/architecture/integration";
import { Runtime } from "@/components/architecture/runtime";

export const metadata: Metadata = {
  openGraph: {
    images: [{ url: `/api/brand/og?page=architecture&v=${brandVersion}`, width: 1200, height: 630 }],
  },
  twitter: {
    card: "summary_large_image",
    images: [`/api/brand/og?page=architecture&v=${brandVersion}`],
  },
  title: "Architecture",
  description:
    "Explore Kegryn's voice runtime, provider integrations and call-bound authorization architecture.",
};

export default function ArchitecturePage() {
  return (
    <main>
      <ArchitectureHero />
      <Runtime />
      <Integration />
    </main>
  );
}
