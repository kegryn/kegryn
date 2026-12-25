import { brandVersion } from "@/lib/brand/tokens";
import type { Metadata } from "next";
import { AboutHero } from "@/components/about/about-hero";
import { Connect } from "@/components/about/connect";
import { Design } from "@/components/about/design";
import { Mission } from "@/components/about/mission";
import { Principles } from "@/components/about/principles";

export const metadata: Metadata = {
  openGraph: {
    images: [{ url: `/api/brand/og?page=about&v=${brandVersion}`, width: 1200, height: 630 }],
  },
  twitter: {
    card: "summary_large_image",
    images: [`/api/brand/og?page=about&v=${brandVersion}`],
  },
  title: "About",
  description:
    "Learn about Kegryn's mission and principles for building infrastructure for autonomous voice agents.",
};

export default function AboutPage() {
  return (
    <main>
      <AboutHero />
      <Mission />
      <Principles />
      <Design />
      <Connect />
    </main>
  );
}
