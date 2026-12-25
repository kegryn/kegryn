import createMDX from "@next/mdx";
import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  pageExtensions: ["ts", "tsx", "mdx"],
  cacheComponents: true,
  partialPrefetching: true,
  outputFileTracingIncludes: {
    "/api/brand/\\[asset\\]": [
      "./lib/brand/assets/*.ttf",
      "./app/(marketing)/blog/_posts/**/page.mdx",
    ],
  },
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

const withMDX = createMDX({
  options: {
    remarkPlugins: ["remark-frontmatter", "remark-gfm"],
    rehypePlugins: ["rehype-slug"],
  },
});

export default withMDX(nextConfig);
