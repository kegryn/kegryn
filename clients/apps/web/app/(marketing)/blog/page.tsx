import { brandVersion } from "@/lib/brand/tokens";
import type { Metadata } from "next";
import { FeaturedPost } from "@/components/blog/featured-post";
import { PostCard } from "@/components/blog/post-card";
import { PageHeader } from "@/components/layout/page-header";
import { Section } from "@/components/layout/section";
import { getPosts } from "@/lib/blog";

export const metadata: Metadata = {
  openGraph: {
    images: [{ url: `/api/brand/og?page=blog&v=${brandVersion}`, width: 1200, height: 630 }],
  },
  twitter: {
    card: "summary_large_image",
    images: [`/api/brand/og?page=blog&v=${brandVersion}`],
  },
  title: "Blog",
  description: "Engineering and product updates from Kegryn.",
};

export default function BlogPage() {
  const [featured, ...posts] = getPosts();
  return (
    <main>
      <Section>
        <PageHeader
          title="Blog"
          description="Engineering and product updates"
        />
        {featured ? (
          <FeaturedPost post={featured} />
        ) : (
          <p className="text-muted-foreground">No articles published yet.</p>
        )}
      </Section>
      {posts.length > 0 && (
        <Section className="border-t">
          <div className="grid gap-8 md:grid-cols-2 xl:grid-cols-3">
            {posts.map((post) => (
              <PostCard key={post.slug} post={post} />
            ))}
          </div>
        </Section>
      )}
    </main>
  );
}
