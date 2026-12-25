import { type Palette, positioning } from "@/lib/brand/tokens";
import { Mark } from "./avatar";
import { Lockup } from "./cover";

export function Announcement({ palette }: { palette: Palette }) {
  return (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        justifyContent: "space-between",
        width: "100%",
        height: "100%",
        padding: 80,
        background: palette.background,
        color: palette.foreground,
      }}
    >
      <Lockup palette={palette} size={64} />
      <div style={{ display: "flex", justifyContent: "center" }}>
        <Mark color={palette.foreground} size={420} />
      </div>
      <div style={{ fontSize: 52, lineHeight: 1.2 }}>{positioning}</div>
    </div>
  );
}
