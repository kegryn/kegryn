import Link from "next/link";
import { consoleUrl } from "./navigation";

const groups = [
  {
    title: "Product",
    links: [
      { label: "Overview", href: "/" },
      { label: "Architecture", href: "/architecture" },
      { label: "Security", href: "/security" },
      { label: "Pricing", href: "/pricing" },
    ],
  },
  {
    title: "Developers",
    links: [
      { label: "Documentation", href: "/docs" },
      { label: "Console", href: consoleUrl },
      { label: "Changelog", href: "/changelog" },
      { label: "System status", href: "/status" },
    ],
  },
  {
    title: "Compare",
    links: [
      { label: "Vapi", href: "/compare/vapi" },
      { label: "Retell AI", href: "/compare/retell" },
      { label: "Bland AI", href: "/compare/bland" },
      { label: "LiveKit", href: "/compare/livekit" },
      { label: "Pipecat", href: "/compare/pipecat" },
    ],
  },
  {
    title: "Company",
    links: [
      { label: "About", href: "/about" },
      { label: "Blog", href: "/blog" },
      { label: "Brand", href: "/brand" },
      { label: "Contact", href: "mailto:contact@kegryn.com" },
    ],
  },
] as const;

const legal = [
  { label: "Terms", href: "/terms" },
  { label: "Privacy", href: "/privacy" },
  { label: "Cookies", href: "/cookies" },
  { label: "DPA", href: "/dpa" },
  { label: "Subprocessors", href: "/subprocessors" },
  { label: "Acceptable use", href: "/acceptable-use" },
  { label: "Refunds", href: "/refunds" },
] as const;

const linkClass =
  "text-muted-foreground transition-colors hover:text-foreground";

export function Footer() {
  return (
    <footer className="border-t border-border">
      <div className="mx-auto flex w-full max-w-7xl flex-col gap-8 px-gutter py-10 md:py-14">
        <div className="grid gap-8 lg:grid-cols-[1fr_3fr]">
          <div className="flex flex-col items-start gap-3">
            <Link href="/" className="text-lg font-semibold tracking-tight">
              Kegryn
            </Link>
            <p className="max-w-xs text-sm text-muted-foreground">
              Telephony-native infrastructure for autonomous voice agents.
            </p>
          </div>
          <nav
            aria-label="Footer navigation"
            className="grid grid-cols-2 gap-8 sm:grid-cols-4"
          >
            {groups.map(({ title, links }) => (
              <div key={title} className="flex min-w-0 flex-col gap-4">
                <h2 className="text-sm font-medium">{title}</h2>
                <ul className="flex flex-col gap-3 text-sm">
                  {links.map(({ label, href }) => (
                    <li key={href}>
                      <Link href={href} className={linkClass}>
                        {label}
                      </Link>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </nav>
        </div>
        <div className="flex flex-col gap-4 border-t pt-6">
          <nav aria-label="Legal navigation">
            <ul className="flex flex-wrap gap-x-5 gap-y-3 text-xs">
              {legal.map(({ label, href }) => (
                <li key={href}>
                  <Link href={href} className={linkClass}>
                    {label}
                  </Link>
                </li>
              ))}
            </ul>
          </nav>
          <p className="text-xs text-muted-foreground">
            © {new Date().getFullYear()} Kegryn
          </p>
        </div>
      </div>
    </footer>
  );
}
