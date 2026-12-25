import { BrandLogo } from "@kegryn/ui/components/brand-logo";
import Link from "next/link";
import { NavLink } from "./nav-link";
import { consoleUrl, navigation } from "./navigation";

export function DesktopNav() {
  return (
    <nav aria-label="Primary navigation" className="hidden md:block">
      <div className="mx-auto flex w-full max-w-7xl items-center justify-between gap-4 px-gutter py-5">
        <Link href="/" className="text-lg font-semibold tracking-tight">
          <BrandLogo />
        </Link>
        <ul className="flex flex-wrap items-center justify-center gap-x-4 gap-y-2 text-sm">
          {navigation.map(({ label, href }) => (
            <li key={href}>
              <NavLink href={href}>{label}</NavLink>
            </li>
          ))}
        </ul>
        <a href={consoleUrl} className="shrink-0 text-sm font-medium">
          Console
        </a>
      </div>
    </nav>
  );
}
