import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { Section } from "@/components/layout/section";

const resources = [
  { title: "Privacy policy", href: "/privacy" },
  { title: "Data processing agreement", href: "/dpa" },
  { title: "Subprocessors", href: "/subprocessors" },
  { title: "Acceptable use policy", href: "/acceptable-use" },
];

export function SecurityResources() {
  return (
    <Section title="Security resources" className="border-t">
      <ul className="divide-y rounded-lg border">
        {resources.map((resource) => (
          <li key={resource.href}>
            <Link
              href={resource.href}
              className="flex items-center justify-between gap-3 p-4 hover:bg-muted"
            >
              {resource.title}
              <span aria-hidden="true">→</span>
            </Link>
          </li>
        ))}
      </ul>
      <div className="flex flex-col items-start gap-3">
        <h3 className="text-heading font-medium">Security inquiries</h3>
        <p className="text-muted-foreground">
          Contact us to discuss security requirements or report a potential
          vulnerability.
        </p>
        <Button
          variant="outline"
          render={<a href="mailto:contact@kegryn.com" />}
          nativeButton={false}
        >
          contact@kegryn.com
        </Button>
      </div>
    </Section>
  );
}
