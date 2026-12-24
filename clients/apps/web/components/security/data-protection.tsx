import Link from "next/link";
import { Section } from "@/components/layout/section";

export function DataProtection() {
  return (
    <Section title="Data protection" className="border-t">
      <div className="grid gap-stack md:grid-cols-2">
        <article className="flex flex-col gap-3">
          <h3 className="text-heading font-medium">PII redaction</h3>
          <p className="text-muted-foreground">
            Kegryn's published plans list always-on PII redaction. Redaction is
            not equivalent to zero data retention.
          </p>
        </article>
        <article className="flex flex-col gap-3">
          <h3 className="text-heading font-medium">Retention and storage</h3>
          <p className="text-muted-foreground">
            Log retention varies by plan. Customer-owned audio storage is
            available on paid plans. Review provider retention policies
            separately.
          </p>
          <Link
            href="/pricing"
            className="text-sm underline underline-offset-4"
          >
            View plan details
          </Link>
        </article>
      </div>
    </Section>
  );
}
