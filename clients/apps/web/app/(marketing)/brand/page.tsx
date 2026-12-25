import type { Metadata } from "next";
import { Applications } from "@/components/brand/applications";
import { Assets } from "@/components/brand/assets";
import { BrandHero } from "@/components/brand/brand-hero";
import { Colors } from "@/components/brand/colors";
import { Graphics } from "@/components/brand/graphics";
import { Identity } from "@/components/brand/identity";
import { Typography } from "@/components/brand/typography";

export const metadata: Metadata = {
  title: "Brand",
  description:
    "Kegryn brand guidelines: wordmark, color palette, typography, graphics and usage.",
};

export default function BrandPage() {
  return (
    <main>
      <BrandHero />
      <Identity />
      <Colors />
      <Typography />
      <Graphics />
      <Applications />
      <Assets />
    </main>
  );
}
