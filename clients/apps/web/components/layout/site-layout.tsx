import type { ReactNode } from "react";
import { DesktopNav } from "./desktop-nav";
import { Footer } from "./footer";
import { MobileNav } from "./mobile-nav";

export function SiteLayout({ children }: { children: ReactNode }) {
  return (
    <>
      <a
        href="#site-content"
        className="sr-only focus:not-sr-only focus:absolute focus:z-50 focus:bg-background focus:p-4"
      >
        Skip to content
      </a>
      <header className="sticky top-0 z-30 border-b border-border bg-background">
        <DesktopNav />
        <MobileNav />
      </header>
      <div
        id="site-content"
        tabIndex={-1}
        className="mx-auto w-full max-w-7xl flex-1 px-gutter"
      >
        {children}
      </div>
      <Footer />
    </>
  );
}
