import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { Section } from "@/components/layout/section";

export function Integration() {
  return (
    <Section title="Bring your own providers" className="border-t">
      <dl className="grid gap-stack md:grid-cols-3">
        {[
          ["BYOC", "SIP carrier"],
          ["BYOM", "AI models"],
          ["BYOS", "Audio storage on paid plans"],
        ].map(([term, description]) => (
          <div key={term} className="flex flex-col gap-2 border-t pt-4">
            <dt className="font-mono text-title">{term}</dt>
            <dd className="text-muted-foreground">{description}</dd>
          </div>
        ))}
      </dl>
      <div className="flex flex-wrap gap-3">
        <Button render={<Link href="/pricing" />} nativeButton={false}>View pricing</Button>
        <Button variant="outline" render={<a href="mailto:contact@kegryn.com" />} nativeButton={false}>Contact sales</Button>
      </div>
    </Section>
  );
}
