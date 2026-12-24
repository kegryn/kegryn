import type { Metadata } from "next";
import { FeaturedPost } from "@/components/blog/featured-post";
import { PostCard } from "@/components/blog/post-card";
import { Section } from "@/components/layout/section";
import { getPosts } from "@/lib/blog";

export const metadata: Metadata = {
  title: "Blog",
  description: "Engineering and product updates from Kegryn.",
};

export default function BlogPage() {
  const [featured, ...posts] = getPosts();
  return (
    <main>
      <Section>
        <header className="flex flex-col gap-2">
          <h1 className="text-title font-medium">Blog</h1>
          <p className="text-heading text-muted-foreground">
            Engineering and product updates.
          </p>
        </header>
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
