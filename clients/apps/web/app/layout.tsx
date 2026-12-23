import type { Metadata } from "next";
import "@kegryn/ui/globals.css";

export const metadata: Metadata = {
  title: {
    default: "Kegryn",
    template: "%s | Kegryn",
  },
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="en" className="dark h-full">
      <body className="min-h-full flex flex-col">{children}</body>
    </html>
  );
}
