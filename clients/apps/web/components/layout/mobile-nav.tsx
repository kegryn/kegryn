"use client";

import { BrandLogo } from "@kegryn/ui/components/brand-logo";
import {
  Sidebar,
  SidebarContent,
  SidebarHeader,
  SidebarProvider,
  SidebarTrigger,
  useSidebar,
} from "@kegryn/ui/components/sidebar";
import Link from "next/link";
import { NavLink } from "./nav-link";
import { consoleUrl, navigation } from "./navigation";

function MobileNavigation() {
  const { openMobile, setOpenMobile } = useSidebar();
  const close = () => setOpenMobile(false);

  return (
    <>
      <div className="flex w-full items-center justify-between px-gutter py-5">
        <Link href="/" className="text-xl font-semibold tracking-tight">
          <BrandLogo />
        </Link>
        <SidebarTrigger
          aria-label="Open navigation"
          aria-expanded={openMobile}
        />
      </div>
      <Sidebar>
        <SidebarHeader className="flex-row items-center justify-between px-6 py-6">
          <Link
            href="/"
            onClick={close}
            className="text-xl font-semibold tracking-tight"
          >
            <BrandLogo />
          </Link>
          <SidebarTrigger aria-label="Close navigation" />
        </SidebarHeader>
        <SidebarContent className="gap-8 px-6 py-4">
          <nav aria-label="Mobile navigation">
            <ul className="flex flex-col gap-1">
              {navigation.map(({ label, href }) => (
                <li key={href}>
                  <NavLink
                    href={href}
                    onClick={close}
                    className="block py-2 text-xl tracking-tight"
                  >
                    {label}
                  </NavLink>
                </li>
              ))}
            </ul>
          </nav>
          <a
            href={consoleUrl}
            onClick={close}
            className="text-xl tracking-tight text-muted-foreground hover:text-foreground"
          >
            Console
          </a>
        </SidebarContent>
      </Sidebar>
    </>
  );
}

export function MobileNav() {
  return (
    <SidebarProvider defaultOpen={false} className="min-h-0 flex-col md:hidden">
      <MobileNavigation />
    </SidebarProvider>
  );
}
