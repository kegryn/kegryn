import type { ReactNode } from "react";
import { ArticleLayout } from "@/components/layout/article-layout";

export default function BlogArticleLayout({
  children,
}: {
  children: ReactNode;
}) {
  return (
    <main>
      <ArticleLayout variant="blog">{children}</ArticleLayout>
    </main>
  );
}
