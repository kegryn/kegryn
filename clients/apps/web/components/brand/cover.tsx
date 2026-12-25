import { type Palette, positioning } from "@/lib/brand/tokens";
import { Mark } from "./avatar";

export function Lockup({ palette, size }: { palette: Palette; size: number }) {
  return (
    <div
      style={{
        display: "flex",
        alignItems: "center",
        gap: size / 5,
        color: palette.foreground,
        fontSize: size,
        fontWeight: 600,
        letterSpacing: -size / 30,
      }}
    >
      <Mark color={palette.foreground} size={size * 1.2} />
      <span>Kegryn</span>
    </div>
  );
}

export function Cover({
  palette,
  height,
}: {
  palette: Palette;
  height: number;
}) {
  const compact = height < 250;
  return (
    <div
      style={{
        display: "flex",
        width: "100%",
        height: "100%",
        background: palette.background,
        alignItems: "center",
        justifyContent: "flex-end",
        padding: compact ? 28 : 64,
        gap: compact ? 32 : 72,
      }}
    >
      <div
        style={{
          display: "flex",
          flexDirection: "column",
          width: compact ? 650 : 760,
          gap: compact ? 8 : 24,
        }}
      >
        <Lockup palette={palette} size={compact ? 36 : 64} />
        <div
          style={{
            color: palette.muted,
            fontSize: compact ? 22 : 38,
            lineHeight: 1.2,
          }}
        >
          {positioning}
        </div>
      </div>
      <Mark color={palette.border} size={compact ? 110 : 280} />
    </div>
  );
}
