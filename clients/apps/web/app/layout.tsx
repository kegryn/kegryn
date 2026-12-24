import type { Metadata } from "next";
import "@kegryn/ui/globals.css";
import { SiteLayout } from "@/components/layout/site-layout";

export const metadata: Metadata = {
  title: {
    default: "Kegryn",
    template: "%s | Kegryn",
  },
  description:
    "Carrier-grade runtime & zero-trust identity for deploying autonomous voice agents.",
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
