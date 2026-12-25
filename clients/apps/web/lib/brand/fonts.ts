import "server-only";

// ImageResponse does not support the existing WOFF2 webfont assets.
// Use its bundled font until licensed static Instrument Sans TTF/OTF
// files are added to the renderer. No remote font requests.
export function brandFonts() {
  return [];
}
