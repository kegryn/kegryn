import "server-only";
import type { ComponentType } from "react";

export interface BlogPost {
  slug: string;
  title: string;
  description: string;
  date: string;
  cover?: string;
  draft?: boolean;
  Content: ComponentType;
}

// Explicit imports keep MDX modules statically discoverable by Turbopack.
const posts: BlogPost[] = [];

export function getPosts() {
  return posts.filter((post) => !post.draft).sort((a, b) => b.date.localeCompare(a.date));
}

export function getPost(slug: string) {
  return getPosts().find((post) => post.slug === slug);
}
