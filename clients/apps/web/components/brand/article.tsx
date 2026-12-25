import type { Palette } from "@/lib/brand/tokens";
import { Lockup } from "./cover";

export function Article({
  palette,
  title,
  date,
}: {
  palette: Palette;
  title: string;
  date: string;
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
      <div style={{ display: "flex", flexDirection: "column", gap: 20 }}>
        <div style={{ fontSize: 24, color: palette.muted }}>Blog</div>
        <div
          style={{ fontSize: title.length > 90 ? 44 : 64, lineHeight: 1.15 }}
        >
          {title}
        </div>
      </div>
      <div style={{ fontSize: 24, color: palette.muted }}>
        {date} · kegryn.com/blog
      </div>
    </div>
  );
}
