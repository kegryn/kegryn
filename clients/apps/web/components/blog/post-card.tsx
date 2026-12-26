import Image from "next/image";
import Link from "next/link";
import type { BlogPost } from "@/lib/blog";

export function PostCard({ post }: { post: BlogPost }) {
  return (
    <Link href={`/blog/${post.slug}`} className="flex flex-col gap-3">
      {post.cover && (
        <Image
          src={post.cover}
          alt=""
          width={1200}
          height={675}
          sizes="(max-width: 767px) 100vw, (max-width: 1279px) 50vw, 33vw"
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
