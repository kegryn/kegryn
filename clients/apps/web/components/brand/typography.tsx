import { Chapter } from "@/components/layout/chapter";

export function Typography() {
  return (
    <Chapter index="03" name="Typography" title="Clarity at every scale.">
      <div className="grid gap-px overflow-hidden rounded-lg border bg-border md:grid-cols-2">
        <figure className="flex flex-col gap-6 bg-card p-6 md:p-10">
          <p className="text-display font-medium" aria-hidden="true">
            Aa
          </p>
          <figcaption className="flex flex-col gap-2">
            <h3 className="text-heading font-medium">Instrument Sans</h3>
            <p className="text-muted-foreground">
              Display, headings and interface copy.
            </p>
          </figcaption>
          <p className="break-words text-lg">
            ABCDEFGHIJKLMNOPQRSTUVWXYZ
            <br />
            abcdefghijklmnopqrstuvwxyz
            <br />
            0123456789
          </p>
        </figure>
        <figure className="flex flex-col gap-6 bg-card p-6 md:p-10">
          <p className="font-mono text-display" aria-hidden="true">
            Aa
          </p>
          <figcaption className="flex flex-col gap-2">
            <h3 className="text-heading font-medium">JetBrains Mono</h3>
            <p className="text-muted-foreground">
              Code, identifiers and operational data.
            </p>
          </figcaption>
          <p className="break-all font-mono text-sm">
            ABCDEFGHIJKLMNOPQRSTUVWXYZ
            <br />
            abcdefghijklmnopqrstuvwxyz
            <br />
            0123456789
          </p>
        </figure>
      </div>
    </Chapter>
  );
}
