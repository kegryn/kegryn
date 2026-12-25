import { brandMetadata, brandVersion } from "@/lib/brand/metadata";
import type { Metadata } from "next";
import "@kegryn/ui/globals.css";
import { SiteLayout } from "@/components/layout/site-layout";

export const metadata: Metadata = {
  ...brandMetadata("home"),
  icons: { icon: [{ url: `/api/brand/favicon?v=${brandVersion}`, type: "image/png", sizes: "64x64" }] },
  metadataBase: new URL("https://kegryn.com"),
  title: {
    default: "Kegryn",
    template: "%s | Kegryn",
  },
  description:
    "The carrier-grade runtime and zero-trust identity proxy for autonomous voice agents.",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="en" className="dark h-full">
      <body className="min-h-full flex flex-col">
        <SiteLayout>{children}</SiteLayout>
      </body>
    </html>
  );
}
