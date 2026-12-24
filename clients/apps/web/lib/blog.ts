import "server-only";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { parse } from "yaml";

export interface BlogPost {
  slug: string;
  title: string;
  description: string;
  date: string;
  cover?: string;
  draft?: boolean;
}

const postsDirectory = join(
  process.cwd(),
  "app",
  "(marketing)",
  "blog",
  "_posts",
);

function readPost(slug: string): BlogPost {
  const source = readFileSync(join(postsDirectory, slug, "page.mdx"), "utf8");
  const frontmatter = source.match(/^---\r?\n([\s\S]*?)\r?\n---(?:\r?\n|$)/);
  if (!frontmatter) throw new Error(`Missing frontmatter: ${slug}`);

  const data = parse(frontmatter[1]);
  if (
    !data ||
    typeof data.title !== "string" ||
    !data.title.trim() ||
    typeof data.description !== "string" ||
    !data.description.trim() ||
    typeof data.created_at !== "string" ||
    !/^\d{4}-\d{2}-\d{2}$/.test(data.created_at) ||
    Number.isNaN(Date.parse(data.created_at)) ||
    new Date(data.created_at).toISOString().slice(0, 10) !== data.created_at ||
    (data.draft !== undefined && typeof data.draft !== "boolean") ||
    (data.cover !== undefined && typeof data.cover !== "string")
  ) {
    throw new Error(`Invalid blog frontmatter: ${slug}`);
  }

  return {
    slug,
    title: data.title,
    description: data.description,
    date: data.created_at,
    cover: data.cover,
    draft: data.draft,
  };
}

export function getPosts(): BlogPost[] {
  return readdirSync(postsDirectory, { withFileTypes: true })
    .filter(
      (entry) =>
        entry.isDirectory() &&
        /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(entry.name) &&
        existsSync(join(postsDirectory, entry.name, "page.mdx")),
    )
    .map((entry) => readPost(entry.name))
    .filter((post) => !post.draft || process.env.NODE_ENV === "development")
    .sort(
      (a, b) => b.date.localeCompare(a.date) || a.slug.localeCompare(b.slug),
    );
}

export function getPost(slug: string): BlogPost | undefined {
  return getPosts().find((post) => post.slug === slug);
}
