import type { ReactNode } from "react";

export default function BlogArticleLayout({ children }: { children: ReactNode }) {
  return <main className="py-section">{children}</main>;
}
