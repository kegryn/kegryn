import { Button } from "@kegryn/ui/components/button";
import { Chapter } from "@/components/layout/chapter";

export function Assets() {
  return (
    <Chapter index="06" name="Assets" title="Brand resources.">
      <div className="flex flex-wrap items-center justify-between gap-4 border-y py-6">
        <div className="flex flex-col gap-1">
          <h3 className="font-medium">Favicon</h3>
          <p className="text-sm text-muted-foreground">
            ICO · Existing website icon
          </p>
        </div>
        <Button
          variant="outline"
          render={<a href="/favicon.ico" download />}
          nativeButton={false}
        >
          Download favicon
        </Button>
      </div>
      <p className="text-sm text-muted-foreground">
        For wordmark files or brand usage inquiries, contact{" "}
        <a
          className="underline underline-offset-4"
          href="mailto:contact@kegryn.com"
        >
          contact@kegryn.com
        </a>
        .
      </p>
    </Chapter>
  );
}
