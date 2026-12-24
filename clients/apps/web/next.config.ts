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
  async redirects() {
    return [
      {
        source: "/llms.txt",
        destination: "https://docs.kegryn.com/llms.txt",
        permanent: true,
      },
      {
        source: "/llms-full.txt",
        destination: "https://docs.kegryn.com/llms-full.txt",
        permanent: true,
      },
      {
        source: "/docs/:path*",
        destination: "https://docs.kegryn.com/:path*",
        permanent: true,
      },
      {
        source: "/status/:path*",
        destination: "https://status.kegryn.com/:path*",
        permanent: true,
      },
    ];
  },
};

export default nextConfig;
