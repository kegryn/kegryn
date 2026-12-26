import type { Metadata } from "next";
import Image from "next/image";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { BlogHero } from "@/components/blog/blog-hero";
import { getPost, getPosts } from "@/lib/blog";

type Props = { params: Promise<{ slug: string }> };

export function generateStaticParams() {
  const posts = getPosts();
  return posts.length
    ? posts.map(({ slug }) => ({ slug }))
    : [{ slug: "_empty" }];
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const post = getPost((await params).slug);
  if (!post) return {};
  const image =
    post.cover ??
    (post.draft
      ? undefined
      : `/api/brand/article?post=${encodeURIComponent(post.slug)}`);
  return {
    title: post.title,
    description: post.description,
    ...(post.draft ? { robots: { index: false, follow: false } } : {}),
    alternates: { canonical: `https://kegryn.com/blog/${post.slug}` },
    openGraph: {
      type: "article",
      title: post.title,
      description: post.description,
      publishedTime: post.date,
      ...(image ? { images: [image] } : {}),
    },
    twitter: {
      card: "summary_large_image",
      ...(image ? { images: [image] } : {}),
    },
  };
}

export default function BlogPage({ params }: Props) {
  return (
    <Suspense fallback={<ArticleSkeleton />}>
      <BlogArticle params={params} />
    </Suspense>
  );
}

function ArticleSkeleton() {
  return (
    <div
      role="status"
      className="mx-auto flex w-full max-w-2xl flex-col gap-stack"
    >
      <p className="text-sm text-muted-foreground">Loading article…</p>
      <div aria-hidden="true" className="flex flex-col gap-4">
        <div className="h-12 rounded-md bg-muted" />
        <div className="h-5 w-3/4 rounded-md bg-muted" />
        <div className="h-5 w-1/3 rounded-md bg-muted" />
        <div className="mt-8 h-5 rounded-md bg-muted" />
        <div className="h-5 rounded-md bg-muted" />
      </div>
    </div>
  );
}

async function BlogArticle({ params }: Props) {
  const post = getPost((await params).slug);
  if (!post) notFound();
  const { default: Content } = await import(`../_posts/${post.slug}/page.mdx`);
  return (
    <article>
      <BlogHero post={post} />
      {post.cover && (
        <Image
          src={post.cover}
          alt=""
          width={1600}
          height={900}
          sizes="(max-width: 1024px) 100vw, 1024px"
          className="mx-auto h-auto w-full max-w-5xl rounded-lg"
        />
      )}
      <div data-prose>
        <Content />
      </div>
    </article>
  );
}
