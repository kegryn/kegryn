import "server-only";
import { createElement, type ReactElement } from "react";
import { ImageResponse } from "next/og";
import { brandFonts } from "./fonts";

export const assetHeaders = {
  "Cache-Control":
    "public, max-age=3600, s-maxage=86400, stale-while-revalidate=3600",
  "X-Content-Type-Options": "nosniff",
};

export function renderImage(
  element: ReactElement,
  width: number,
  height: number,
  filename: string,
) {
  const fonts = brandFonts();
  return new ImageResponse(
    createElement(
      "div",
      {
        style: {
          display: "flex",
          width: "100%",
          height: "100%",
          fontFamily: "Instrument Sans",
        },
      },
      element,
    ),
    {
      width,
      height,
      ...(fonts.length ? { fonts } : {}),
      headers: {
        ...assetHeaders,
        "Content-Disposition": `inline; filename="${filename}.png"`,
      },
    },
  );
}
