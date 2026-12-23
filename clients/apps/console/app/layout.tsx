import type { Metadata } from "next";
import { Providers } from "@/components/providers";
import "@kegryn/ui/globals.css";

export const metadata: Metadata = {
  title: "Kegryn Console",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="en" className="dark h-full">
      <body className="min-h-full flex flex-col">
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
