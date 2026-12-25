import type { Metadata } from "next";
import { ArchitectureHero } from "@/components/architecture/architecture-hero";
import { MediaCapabilities } from "@/components/architecture/media-capabilities";
import { Integration } from "@/components/architecture/integration";
import { Runtime } from "@/components/architecture/runtime";

export const metadata: Metadata = {
  title: "Architecture",
  description:
    "Explore Kegryn's voice runtime, provider integrations and call-bound authorization architecture.",
};

export default function ArchitecturePage() {
  return (
    <main>
      <ArchitectureHero />
      <Runtime />
      <MediaCapabilities />
      <Integration />
    </main>
  );
}
