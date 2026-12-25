import "server-only";
import type { ReactElement } from "react";
import { ImageResponse } from "next/og";
import { brandFonts } from "./fonts";

export const assetHeaders = {
  "Cache-Control": "public, max-age=3600, s-maxage=86400",
  "X-Content-Type-Options": "nosniff",
};

export function renderImage(element: ReactElement, width: number, height: number, filename: string, immutable = false) {
  const fonts = brandFonts();
  return new ImageResponse(element, {
    width,
    height,
    ...(fonts.length ? { fonts } : {}),
    headers: { ...assetHeaders, ...(immutable ? { "Cache-Control": "public, max-age=31536000, immutable" } : {}), "Content-Disposition": `inline; filename="${filename}.png"` },
  });
}
