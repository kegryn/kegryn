import type { Palette } from "@/lib/brand/tokens";
import { Mark } from "./avatar";
import { Lockup } from "./cover";

export function OpenGraph({
  palette,
  title,
  description,
}: {
  palette: Palette;
  title: string;
  description: string;
}) {
  return (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        justifyContent: "space-between",
        width: "100%",
        height: "100%",
        padding: 64,
        background: palette.background,
        color: palette.foreground,
      }}
    >
      <Lockup palette={palette} size={48} />
      <div style={{ display: "flex", alignItems: "center", gap: 32 }}>
        <div
          style={{
            display: "flex",
            flexDirection: "column",
            width: 760,
            gap: 20,
          }}
        >
          <div style={{ fontSize: 64, lineHeight: 1.1, letterSpacing: -2 }}>
            {title}
          </div>
          <div style={{ fontSize: 30, color: palette.muted }}>
            {description}
          </div>
        </div>
        <Mark color={palette.border} size={260} />
      </div>
      <div style={{ fontSize: 24, color: palette.muted }}>kegryn.com</div>
    </div>
  );
}
