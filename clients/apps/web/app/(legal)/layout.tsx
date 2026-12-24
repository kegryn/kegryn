import type { ReactNode } from "react";
import { ArticleLayout } from "@/components/layout/article-layout";

export default function LegalLayout({ children }: { children: ReactNode }) {
  return <ArticleLayout>{children}</ArticleLayout>;
}
