export const positioning = "The carrier-grade runtime and zero-trust identity proxy for autonomous voice agents.";

export const palettes = {
  dark: { background: "#09090B", foreground: "#FAFAFA", muted: "#A1A1AA", border: "#27272A" },
  light: { background: "#FAFAFA", foreground: "#09090B", muted: "#52525B", border: "#E4E4E7" },
} as const;

export type Theme = keyof typeof palettes;
export type Palette = (typeof palettes)[Theme];
export { passage } from "@kegryn/ui/lib/brand";

// Bump when renderer templates, fonts, geometry or presets change.
export const brandVersion = "2";
