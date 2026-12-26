import Image from "next/image";
import Link from "next/link";
import type { BlogPost } from "@/lib/blog";

export function FeaturedPost({ post }: { post: BlogPost }) {
  return (
    <Link
      href={`/blog/${post.slug}`}
      className="grid items-end gap-stack lg:grid-cols-2"
    >
      <div className="flex flex-col gap-stack">
        <h2 className="text-title font-medium">{post.title}</h2>
        <p className="text-muted-foreground">{post.description}</p>
        <time dateTime={post.date} className="text-sm text-muted-foreground">
          {post.date}
        </time>
      </div>
      {post.cover && (
        <Image
          src={post.cover}
          alt=""
          width={1200}
          height={675}
          sizes="(max-width: 1023px) 100vw, 50vw"
          className="aspect-video w-full rounded-lg object-cover"
        />
      )}
    </Link>
  );
}
