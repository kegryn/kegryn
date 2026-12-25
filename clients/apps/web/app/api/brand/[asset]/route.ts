import { createElement } from "react";
import { Announcement } from "@/components/brand/announcement";
import { Article } from "@/components/brand/article";
import { Avatar } from "@/components/brand/avatar";
import { Cover, Lockup } from "@/components/brand/cover";
import { OpenGraph } from "@/components/brand/open-graph";
import { brandFonts } from "@/lib/brand/fonts";
import { covers, pages } from "@/lib/brand/presets";
import { assetHeaders, renderImage } from "@/lib/brand/render";
import { brandVersion, palettes, passage } from "@/lib/brand/tokens";
import { getPost } from "@/lib/blog";

export const runtime = "nodejs";

const assetParameters: Record<string, readonly string[]> = {
  logo: ["format"],
  cover: ["platform"],
  og: ["page", "post"],
  article: ["post"],
};

function invalid(message: string, status = 400) {
  return Response.json(
    { error: message },
    { status, headers: { "Cache-Control": "no-store" } },
  );
}

function renderSvg(svg: string, filename: string, immutable: boolean) {
  return new Response(svg, {
    headers: {
      ...assetHeaders,
      ...(immutable
        ? { "Cache-Control": "public, max-age=31536000, immutable" }
        : {}),
      "Content-Type": "image/svg+xml",
      "Content-Disposition": `inline; filename="${filename}.svg"`,
    },
  });
}

export async function GET(
  request: Request,
  { params }: { params: Promise<{ asset: string }> },
) {
  const { asset } = await params;
  const query = new URL(request.url).searchParams;
  const theme = query.get("theme") ?? "dark";

  if (theme !== "dark" && theme !== "light") {
    return invalid("Invalid theme");
  }

  const palette = palettes[theme];
  const version = query.get("v");

  if (version !== null && version !== brandVersion) {
    return invalid("Unknown asset version", 404);
  }

  const immutable =
    version === brandVersion && !query.has("post") && asset !== "article";
  const allowed = [
    "theme",
    "v",
    ...(Object.hasOwn(assetParameters, asset) ? assetParameters[asset] : []),
  ];

  for (const key of query.keys()) {
    if (!allowed.includes(key) || query.getAll(key).length !== 1) {
      return invalid("Invalid query parameter");
    }
  }

  switch (asset) {
    case "symbol": {
      const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">
  <path fill="${palette.foreground}" d="${passage}"/>
</svg>`;

      return renderSvg(svg, "kegryn-symbol", immutable);
    }

    case "favicon":
      return renderImage(
        createElement(Avatar, { palette, size: 38 }),
        64,
        64,
        "kegryn-favicon",
        immutable,
      );

    case "logo": {
      const format = query.get("format") ?? "png";

      if (format !== "png" && format !== "svg") {
        return invalid("Invalid format");
      }

      if (format === "svg") {
        const font = brandFonts()[1].data.toString("base64");
        const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 420 120">
  <style>
    @font-face {
      font-family: Instrument Sans;
      src: url(data:font/ttf;base64,${font}) format('truetype');
      font-weight: 600;
    }
  </style>
  <g fill="${palette.foreground}">
    <path d="${passage}" transform="translate(10 10)"/>
    <text x="120" y="83" font-family="Instrument Sans,sans-serif" font-weight="600" font-size="76" letter-spacing="-2">Kegryn</text>
  </g>
</svg>`;

        return renderSvg(svg, "kegryn-logo", immutable);
      }

      return renderImage(
        createElement(
          "div",
          {
            style: {
              display: "flex",
              width: "100%",
              height: "100%",
              alignItems: "center",
              justifyContent: "center",
              background: palette.background,
            },
          },
          createElement(Lockup, { palette, size: 120 }),
        ),
        1000,
        320,
        "kegryn-logo",
        immutable,
      );
    }

    case "avatar":
      return renderImage(
        createElement(Avatar, { palette }),
        1024,
        1024,
        "kegryn-avatar",
        immutable,
      );

    case "cover": {
      const platform = query.get("platform") ?? "x";

      if (platform !== "x" && platform !== "linkedin" && platform !== "github") {
        return invalid("Invalid platform");
      }

      const { width, height } = covers[platform];

      return renderImage(
        createElement(Cover, { palette, height }),
        width,
        height,
        `kegryn-${platform}`,
        immutable,
      );
    }

    case "announcement":
      return renderImage(
        createElement(Announcement, { palette }),
        1200,
        1200,
        "kegryn-announcement",
        immutable,
      );

    case "article":
    case "og": {
      const slug = query.get("post");

      if (slug !== null || asset === "article") {
        if (
          !slug ||
          slug.length > 100 ||
          !/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(slug) ||
          query.has("page")
        ) {
          return invalid("Invalid post");
        }

        const post = getPost(slug);

        if (!post || post.draft) {
          return invalid("Post not found", 404);
        }

        return renderImage(
          createElement(Article, {
            palette,
            title: post.title.slice(0, 150),
            date: post.date,
          }),
          1200,
          630,
          "kegryn-article",
        );
      }

      const page = query.get("page") ?? "home";

      if (!Object.hasOwn(pages, page)) {
        return invalid("Unknown page", 404);
      }

      return renderImage(
        createElement(OpenGraph, {
          palette,
          ...pages[page as keyof typeof pages],
        }),
        1200,
        630,
        "kegryn-og",
        immutable,
      );
    }

    default:
      return invalid("Unknown asset", 404);
  }
}
