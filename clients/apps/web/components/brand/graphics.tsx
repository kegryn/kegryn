import { BrandFlow } from "@/components/graphics/brand-flow";
import { IdentityBoundary } from "@/components/graphics/identity-boundary";
import { InfrastructureTopology } from "@/components/graphics/infrastructure-topology";
import { Waveform } from "@/components/graphics/waveform";
import { Chapter } from "@/components/layout/chapter";

const graphics = [
  { name: "Voice and signal", Graphic: Waveform },
  { name: "Identity and boundaries", Graphic: IdentityBoundary },
  { name: "Connectivity", Graphic: InfrastructureTopology },
  { name: "Brand flow", Graphic: BrandFlow },
];

export function Graphics() {
  return (
    <Chapter index="04" name="Graphics" title="A language of signals.">
      <div className="grid gap-px overflow-hidden rounded-lg border bg-border sm:grid-cols-2">
        {graphics.map(({ name, Graphic }) => (
          <figure
            key={name}
            className="flex min-w-0 flex-col gap-4 bg-card p-6"
          >
            <div className="flex aspect-[3/2] items-center justify-center">
              <div className="w-full max-w-xs">
                <Graphic />
              </div>
            </div>
            <figcaption className="text-sm text-muted-foreground">
              {name}
            </figcaption>
          </figure>
        ))}
      </div>
      <p className="text-muted-foreground">
        Use graphics to explain voice, connectivity and authorization. Keep
        operational illustrations distinct from live telemetry.
      </p>
    </Chapter>
  );
}
