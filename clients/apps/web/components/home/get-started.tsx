import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { Section } from "@/components/layout/section";

export function GetStarted() {
  return (
    <Section className="items-center border-t text-center">
      <h2 className="text-title font-medium">Build your next voice agent.</h2>
      <div className="flex flex-wrap justify-center gap-3">
        <Button render={<Link href="/pricing" />} nativeButton={false}>
          View pricing
        </Button>
        <Button
          variant="outline"
          render={<a href="mailto:contact@kegryn.com" />}
          nativeButton={false}
        >
          Contact sales
        </Button>
      </div>
    </Section>
  );
}
