import { type Palette, passage } from "@/lib/brand/tokens";

export function Mark({ color, size }: { color: string; size: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 100 100"
      fill={color}
      role="img"
      aria-label="Kegryn"
    >
      <path d={passage} />
    </svg>
  );
}

export function Avatar({
  palette,
  size = 540,
}: {
  palette: Palette;
  size?: number;
}) {
  return (
    <div
      style={{
        display: "flex",
        width: "100%",
        height: "100%",
        alignItems: "center",
        justifyContent: "center",
        background: palette.background,
      }}
    >
      <Mark color={palette.foreground} size={size} />
    </div>
  );
}
