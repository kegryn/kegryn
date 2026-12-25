import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { Section } from "@/components/layout/section";

export default function NotFound() {
  return (
    <main>
      <Section>
        <header className="flex max-w-2xl flex-col gap-stack">
          <p className="font-mono text-sm text-muted-foreground">404</p>
          <h1 className="text-display font-medium">Page not found.</h1>
          <p className="text-lg text-muted-foreground">
            The page you requested does not exist or has moved. Check the
            address or use one of the links below.
          </p>
        </header>
        <div className="flex flex-wrap gap-3">
          <Button render={<Link href="/" />} nativeButton={false}>
            Back to overview
          </Button>
          <Button
            variant="outline"
            render={<Link href="/pricing" />}
            nativeButton={false}
          >
            View pricing
          </Button>
        </div>
      </Section>
    </main>
  );
}
