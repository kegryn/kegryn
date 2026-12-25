import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { Chapter } from "@/components/layout/chapter";

export function Connect() {
  return (
    <Chapter index="04" name="Connect" title="Build with us.">
      <div className="flex flex-wrap gap-3">
        <Button
          render={<a href="mailto:contact@kegryn.com" />}
          nativeButton={false}
        >
          Contact us
        </Button>
        <Button
          variant="outline"
          render={<Link href="/docs" />}
          nativeButton={false}
        >
          Documentation
        </Button>
      </div>
    </Chapter>
  );
}
