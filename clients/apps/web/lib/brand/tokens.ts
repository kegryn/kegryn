export const positioning = "The carrier-grade runtime and zero-trust identity proxy for autonomous voice agents.";

export const palettes = {
  dark: { background: "#09090B", foreground: "#FAFAFA", muted: "#A1A1AA", border: "#27272A" },
  light: { background: "#FAFAFA", foreground: "#09090B", muted: "#52525B", border: "#E4E4E7" },
} as const;

export type Theme = keyof typeof palettes;
export type Palette = (typeof palettes)[Theme];
export const passage = "M10 12H37V29H27V71H37V88H10Z M63 12H90V88H63V71H73V29H63Z M37 42H63V58H37Z";
