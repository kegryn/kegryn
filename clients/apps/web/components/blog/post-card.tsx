import Link from "next/link";
import type { BlogPost } from "@/lib/blog";

export function PostCard({ post }: { post: BlogPost }) {
  return (
    <Link href={`/blog/${post.slug}`} className="flex flex-col gap-3">
      {post.cover && (
        <img
          src={post.cover}
          alt=""
          className="aspect-video w-full rounded-lg object-cover"
        />
      )}
      <h2 className="text-lg font-medium">{post.title}</h2>
      <time dateTime={post.date} className="text-sm text-muted-foreground">
        {post.date}
      </time>
    </Link>
  );
}
