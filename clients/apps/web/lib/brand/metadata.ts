import type { Metadata } from "next";
import { pages } from "./presets";

// Bump when any renderer template, font, geometry or preset changes.
export const brandVersion = "2";

export function brandMetadata(page: keyof typeof pages): Metadata {
  const url = `/api/brand/og?page=${page}&v=${brandVersion}`;
  return {
    openGraph: {
      images: [{ url, width: 1200, height: 630, alt: pages[page].title }],
    },
    twitter: { card: "summary_large_image", images: [url] },
  };
}
