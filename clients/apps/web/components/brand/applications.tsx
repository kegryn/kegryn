import { Chapter } from "@/components/layout/chapter";
import { Waveform } from "@/components/graphics/waveform";

export function Applications() {
  return (
    <Chapter index="05" name="Applications" title="Identity in context.">
      <div className="grid gap-px overflow-hidden rounded-lg border bg-border md:grid-cols-2">
        <figure className="flex aspect-square flex-col justify-between bg-card p-6 md:p-10">
          <span className="text-lg font-semibold tracking-tight">Kegryn</span>
          <Waveform />
          <p className="text-title font-medium">
            Infrastructure for intelligence.
          </p>
        </figure>
        <figure className="flex aspect-square flex-col justify-between bg-foreground p-6 text-background md:p-10">
          <span className="font-mono text-xs">VOICE / IDENTITY</span>
          <p className="text-title font-medium">
            Intelligence. With boundaries.
          </p>
          <span className="text-lg font-semibold tracking-tight">Kegryn</span>
        </figure>
      </div>
      <p className="text-sm text-muted-foreground">
        Illustrative brand compositions. Provider marks identify integrations
        only and must not imply endorsement.
      </p>
    </Chapter>
  );
}
