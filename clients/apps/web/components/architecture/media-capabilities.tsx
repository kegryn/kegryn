import { MediaCapabilities as MediaGraphic } from "@/components/graphics/media-capabilities";
import { Section } from "@/components/layout/section";

export function MediaCapabilities() {
  return (
    <Section className="border-t">
      <div className="grid items-center gap-stack lg:grid-cols-2">
        <div className="flex flex-col gap-3">
          <h2 className="text-title font-medium">
            Telephony-native voice activity detection.
          </h2>
          <p className="text-muted-foreground">
            Dual-rate VAD supports 8 and 16 kHz audio inputs.
          </p>
        </div>
        <figure className="flex flex-col gap-3 rounded-lg border bg-card p-5">
          <MediaGraphic />
          <figcaption className="text-xs text-muted-foreground">
            Illustrative VAD inputs, not a SIP codec compatibility matrix.
          </figcaption>
        </figure>
      </div>
    </Section>
  );
}
