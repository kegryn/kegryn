import "server-only";
import type { ComponentType } from "react";
import Post0 from "@/app/(marketing)/blog/_posts/call-bound-identity/page.mdx";
import Post1 from "@/app/(marketing)/blog/_posts/infrastructure-sovereignty/page.mdx";
import Post2 from "@/app/(marketing)/blog/_posts/designing-voice-runtime/page.mdx";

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
const posts: BlogPost[] = [
  { slug: "call-bound-identity", title: "Why voice agents need call-bound identity", description: "Separating model decisions from authorization during live calls.", date: "2026-12-24", draft: true, Content: Post0 },
  { slug: "infrastructure-sovereignty", title: "Infrastructure sovereignty for voice agents", description: "Why carrier, model and storage choices matter in voice infrastructure.", date: "2026-12-24", draft: true, Content: Post1 },
  { slug: "designing-voice-runtime", title: "Designing a production voice runtime", description: "A look at latency, observability and reliability in real-time voice systems.", date: "2026-12-24", draft: true, Content: Post2 },
];

export function getPosts() {
  return posts.filter((post) => !post.draft || process.env.NODE_ENV === "development").sort((a, b) => b.date.localeCompare(a.date));
}

export function getPost(slug: string) {
  return getPosts().find((post) => post.slug === slug);
}
