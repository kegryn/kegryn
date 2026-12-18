import type { NextConfig } from "next";
import { env } from "./env";

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  async rewrites() {
    return [
      {
        source: "/api/v1/:path*",
        destination: new URL("/v1/:path*", env.BACKEND_URL).href,
      },
    ];
  },
  transpilePackages: ["@kegryn/ui", "@kegryn/utils"],
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
