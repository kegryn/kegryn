import { Chapter } from "@/components/layout/chapter";

const foundation = [
  { name: "Canvas", token: "background", dark: "#09090B", light: "#FAFAFA" },
  { name: "Surface", token: "card", dark: "#111113", light: "#FFFFFF" },
  { name: "Hairline", token: "border", dark: "#27272A", light: "#E4E4E7" },
  {
    name: "Primary text",
    token: "foreground",
    dark: "#FAFAFA",
    light: "#09090B",
  },
  {
    name: "Muted text",
    token: "muted-foreground",
    dark: "#A1A1AA",
    light: "#52525B",
  },
] as const;

const semantics = [
  {
    name: "Signal emerald",
    token: "signal",
    dark: "#10B981",
    light: "#059669",
    usage: "Active calls, verified identity and live connections.",
  },
  {
    name: "Warning amber",
    token: "warning",
    dark: "#F59E0B",
    light: "#B45309",
    usage: "Warnings and preview availability.",
  },
  {
    name: "Error red",
    token: "destructive",
    dark: "#EF4444",
    light: "#DC2626",
    usage: "Failures, revoked credentials and blocked actions.",
  },
] as const;

export function Colors() {
  return (
    <Chapter index="02" name="Color" title="Neutral by default.">
      <h3 className="text-heading font-medium">Foundation</h3>
      <ul className="grid grid-cols-2 gap-px overflow-hidden rounded-lg border bg-border sm:grid-cols-3 lg:grid-cols-5">
        {foundation.map((color) => (
          <li
            key={color.token}
            className="flex min-w-0 flex-col gap-3 bg-background p-3"
          >
            <div
              aria-hidden="true"
              className="aspect-square rounded-sm border"
              style={{ backgroundColor: color.dark }}
            />
            <div>
              <h4 className="font-medium">{color.name}</h4>
              <p className="font-mono text-xs text-muted-foreground">
                {color.dark}
              </p>
            </div>
          </li>
        ))}
      </ul>
      <h3 className="text-heading font-medium">Semantic colors</h3>
      <ul className="grid gap-px overflow-hidden rounded-lg border bg-border md:grid-cols-3">
        {semantics.map((color) => (
          <li
            key={color.token}
            className="flex flex-col gap-3 bg-background p-4"
          >
            <div
              aria-hidden="true"
              className="h-24 rounded-sm"
              style={{ backgroundColor: color.dark }}
            />
            <h4 className="font-medium">{color.name}</h4>
            <p className="font-mono text-xs text-muted-foreground">
              {color.dark}
            </p>
            <p className="text-sm text-muted-foreground">{color.usage}</p>
          </li>
        ))}
      </ul>
      <p className="max-w-2xl text-muted-foreground">
        Reserve accent colors for meaningful states. Pair them with text or
        icons. Primary controls use the neutral foreground and background.
      </p>
      <h3 className="text-heading font-medium">Light reference palette</h3>
      <p className="text-sm text-muted-foreground">
        Reserved for future light surfaces. Signal green is not suitable for
        normal-sized text on white without a darker accessible variant.
      </p>
      <ul className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {[...foundation, ...semantics].map((color) => (
          <li key={color.token} className="flex flex-col gap-2">
            <div
              aria-hidden="true"
              className="h-12 rounded-sm border"
              style={{ backgroundColor: color.light }}
            />
            <span className="text-sm">{color.name}</span>
            <span className="font-mono text-xs text-muted-foreground">
              {color.light}
            </span>
          </li>
        ))}
      </ul>
    </Chapter>
  );
}
