import type { MetadataRoute } from "next";

const BASE_URL = "https://kegryn.com";

const routes = [
  "/",
  "/about",
  "/architecture",
  "/brand",
  "/changelog",
  "/contact",
  "/pricing",
  "/security",
  "/compare",
  "/compare/vapi",
  "/compare/retell",
  "/compare/bland",
  "/compare/livekit",
  "/compare/pipecat",
  "/acceptable-use",
  "/cookies",
  "/dpa",
  "/privacy",
  "/refunds",
  "/subprocessors",
  "/terms",
] as const;

export default function sitemap(): MetadataRoute.Sitemap {
  return routes.map((route) => ({
    url: new URL(route, BASE_URL).href,
  }));
}
