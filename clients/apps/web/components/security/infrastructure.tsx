import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { Section } from "@/components/layout/section";

export function Infrastructure() {
  return (
    <Section className="border-t">
      <div className="grid gap-stack lg:grid-cols-[1fr_2fr]">
        <h2 className="text-title font-medium">Infrastructure sovereignty</h2>
        <div className="flex flex-col items-start gap-4">
          <p>
            Choose your SIP carrier, models and S3-compatible audio storage on
            paid plans.
          </p>
          <p className="text-sm text-muted-foreground">
            Provider ownership alone does not guarantee data residency or
            compliance.
          </p>
          <Button
            variant="outline"
            render={<Link href="/architecture" />}
            nativeButton={false}
          >
            Explore integrations
          </Button>
        </div>
      </div>
    </Section>
  );
}
