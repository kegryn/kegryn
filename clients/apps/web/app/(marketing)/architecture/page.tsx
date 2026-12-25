import { brandMetadata } from "@/lib/brand/metadata";
import type { Metadata } from "next";
import { ArchitectureHero } from "@/components/architecture/architecture-hero";
import { Integration } from "@/components/architecture/integration";
import { Runtime } from "@/components/architecture/runtime";

export const metadata: Metadata = {
  ...brandMetadata("architecture"),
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
