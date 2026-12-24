import type { BlogPost } from "@/lib/blog";

export function BlogHero({ post }: { post: BlogPost }) {
  return (
    <header className="mx-auto flex max-w-3xl flex-col items-center gap-stack text-center">
      <h1 className="text-display font-medium">{post.title}</h1>
      <p className="text-lg text-muted-foreground">{post.description}</p>
      <time dateTime={post.date} className="text-sm text-muted-foreground">
        {post.date}
      </time>
    </header>
  );
}
