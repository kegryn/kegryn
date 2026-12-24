import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { BlogHero } from "@/components/blog/blog-hero";
import { ProseWrapper } from "@/components/mdx/prose-wrapper";
import { getPost, getPosts } from "@/lib/blog";

type Props = { params: Promise<{ slug: string }> };

export function generateStaticParams() {
  const posts = getPosts();
  return posts.length ? posts.map(({ slug }) => ({ slug })) : [{ slug: "_empty" }];
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const post = getPost((await params).slug);
  if (!post) return {};
  return {
    title: post.title,
    description: post.description,
    alternates: { canonical: `https://kegryn.com/blog/${post.slug}` },
    openGraph: { type: "article", title: post.title, description: post.description, publishedTime: post.date, ...(post.cover ? { images: [post.cover] } : {}) },
  };
}

export default async function BlogArticle({ params }: Props) {
  const post = getPost((await params).slug);
  if (!post) notFound();
  const { Content } = post;
  return (
    <article className="flex flex-col gap-10">
      <BlogHero post={post} />
      {post.cover && <img src={post.cover} alt="" className="mx-auto w-full max-w-5xl rounded-lg" />}
      <ProseWrapper className="mx-auto flex w-full max-w-2xl flex-col gap-stack">
        <Content />
      </ProseWrapper>
    </article>
  );
}
