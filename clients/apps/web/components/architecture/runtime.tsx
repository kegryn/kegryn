import { Waveform } from "@/components/graphics/waveform";
import { Section } from "@/components/layout/section";

export function Runtime() {
  return (
    <Section title="Voice runtime" className="border-t">
      <div className="grid items-center gap-stack lg:grid-cols-2">
        <figure className="flex flex-col gap-5 rounded-lg border bg-card p-5 md:p-8">
          <div className="flex items-center justify-between gap-3 font-mono text-xs">
            <span className="text-muted-foreground">Voice session</span>
            <span className="flex items-center gap-2 text-signal">
              <span className="size-2 rounded-full bg-signal" />
              Active
            </span>
          </div>
          <Waveform />
          <div className="grid grid-cols-2 gap-3 border-t pt-4">
            <div>
              <p className="text-xs text-muted-foreground">
                Voice activity detection
              </p>
              <p className="font-mono text-heading">8 / 16 kHz</p>
            </div>
            <div>
              <p className="text-xs text-muted-foreground">Carrier</p>
              <p className="font-mono text-heading">BYOC</p>
            </div>
          </div>
          <figcaption className="text-xs text-muted-foreground">
            Illustrative session, not live telemetry.
          </figcaption>
        </figure>
        <div className="flex flex-col gap-3">
          <h3 className="text-title font-medium">Built around the call.</h3>
          <p className="text-muted-foreground">
            Connect your SIP carrier and model providers. Keep voice activity
            and call context at the center of the runtime.
          </p>
        </div>
      </div>
    </Section>
  );
}
