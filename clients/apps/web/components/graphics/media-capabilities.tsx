export function MediaCapabilities() {
  return (
    <div className="grid gap-4">
      {[
        { rate: "8 kHz", label: "Narrowband VAD", count: 32 },
        { rate: "16 kHz", label: "Wideband VAD", count: 64 },
      ].map(({ rate, label, count }) => (
        <div
          key={rate}
          className="flex flex-col gap-3 rounded-lg border bg-background p-4"
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-sm text-muted-foreground">{label}</span>
            <span className="font-mono text-sm">{rate}</span>
          </div>
          <svg viewBox="0 0 320 48" className="w-full" aria-hidden="true">
            {Array.from({ length: count }, (_, i) => {
              const x = (i * 320) / count;
              const h =
                3 +
                Math.abs(
                  Math.sin((i * 16) / count) * Math.cos((i * 43) / count),
                ) *
                  40;
              return (
                <rect
                  key={x}
                  x={x}
                  y={24 - h / 2}
                  width={320 / count - 2}
                  height={h}
                  rx="1"
                  fill="var(--signal)"
                />
              );
            })}
          </svg>
        </div>
      ))}
    </div>
  );
}
