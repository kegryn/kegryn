import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  // Session-gated layouts cannot render their child segments during static validation.
  experimental: { instantInsights: { validationLevel: "manual-warning" } },
  async rewrites() {
    const backend = new URL(process.env.BACKEND_URL ?? "");
    if (
      !["http:", "https:"].includes(backend.protocol) ||
      backend.username ||
      backend.password ||
      backend.pathname !== "/" ||
      backend.search ||
      backend.hash
    ) {
      throw new Error("BACKEND_URL must be an HTTP or HTTPS origin");
    }
    return [
      {
        source: "/api/v1/:path*",
        destination: `${backend.origin}/v1/:path*`,
      },
    ];
  },
  transpilePackages: ["@kegryn/ui"],
};

export default nextConfig;
