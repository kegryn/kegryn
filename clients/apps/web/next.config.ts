import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  transpilePackages: ["@kegryn/ui"],
  async headers() {
    return [
      {
        source: "/:path*.md",
        headers: [
          {
            key: "X-Robots-Tag",
            value: "noindex, follow",
          },
          {
            key: "Content-Type",
            value: "text/markdown; charset=utf-8",
          },
        ],
      },
    ];
  },
};

export default nextConfig;
