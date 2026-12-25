import { Chapter } from "@/components/layout/chapter";

export function Identity() {
  return (
    <Chapter index="01" name="Identity" title="The wordmark.">
      <div className="grid overflow-hidden rounded-lg border md:grid-cols-2">
        <div className="flex aspect-[3/2] items-center justify-center bg-card p-8">
          <span className="text-display font-semibold tracking-tight">
            Kegryn
          </span>
        </div>
        <div className="flex aspect-[3/2] items-center justify-center bg-foreground p-8 text-background">
          <span className="text-display font-semibold tracking-tight">
            Kegryn
          </span>
        </div>
      </div>
      <p className="max-w-2xl text-muted-foreground">
        Use Instrument Sans Semibold with tight tracking. Write Kegryn with a
        capital K and retain clear space of at least the height of the K. The
        current identity is a text wordmark.
      </p>
    </Chapter>
  );
}
