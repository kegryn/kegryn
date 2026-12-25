import { MediaCapabilities } from "@/components/graphics/media-capabilities";
import { Section } from "@/components/layout/section";

export function Runtime() {
  return (
    <Section className="border-t">
      <div className="grid items-start gap-stack lg:grid-cols-[1fr_2fr]">
        <header className="flex flex-col gap-3">
          <h2 className="text-title font-medium">Built around the call.</h2>
          <p className="text-muted-foreground">
            Telephony-native voice activity detection supports 8 and 16 kHz
            audio inputs.
          </p>
        </header>
        <figure className="flex flex-col gap-3">
          <MediaCapabilities />
          <figcaption className="text-xs text-muted-foreground">
            Illustrative VAD inputs, not a SIP codec compatibility matrix.
          </figcaption>
        </figure>
      </div>
    </Section>
  );
}
