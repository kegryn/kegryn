import { cn } from "@kegryn/ui/lib/utils";
import type { ComponentProps } from "react";

type ArticleLayoutProps = ComponentProps<"div"> & {
  variant?: "legal" | "blog";
};

export function ArticleLayout({
  variant = "legal",
  className,
  children,
  ...props
}: ArticleLayoutProps) {
  return (
    <div
      className={cn(
        "mx-auto w-full min-w-0 py-section",
        variant === "legal" ? "max-w-2xl" : "max-w-5xl",
        "[&_article]:flex [&_article]:flex-col [&_article]:gap-10",
        variant === "legal" &&
          "[&_article>header]:flex [&_article>header]:flex-col [&_article>header]:gap-3 [&_article>header]:border-b [&_article>header]:pb-6",
        variant === "legal" && "[&_h1]:text-title [&_h1]:font-semibold",
        "[&_h2]:text-heading [&_h2]:font-medium",
        "[&_h3]:text-lg [&_h3]:font-medium",
        "[&_section]:flex [&_section]:min-w-0 [&_section]:flex-col [&_section]:gap-stack",
        "[&_p]:leading-relaxed [&_p]:text-muted-foreground [&_p]:wrap-break-word",
        variant === "legal" && "[&_article>header>p]:text-sm",
        variant === "blog" &&
          "[&_article>div[data-prose]]:mx-auto [&_article>div[data-prose]]:flex [&_article>div[data-prose]]:w-full [&_article>div[data-prose]]:min-w-0 [&_article>div[data-prose]]:max-w-2xl [&_article>div[data-prose]]:flex-col [&_article>div[data-prose]]:gap-stack",
        variant === "blog" &&
          "[&_pre]:overflow-x-auto [&_pre]:rounded-lg [&_pre]:border [&_pre]:bg-card [&_pre]:p-4 [&_blockquote]:border-l [&_blockquote]:pl-4 [&_img]:rounded-lg [&_hr]:border-border",
        "[&_a]:text-foreground [&_a]:underline [&_a]:underline-offset-4",
        "[&_code]:wrap-break-word [&_code]:text-sm",
        "[&_ul]:list-disc [&_ol]:list-decimal [&_ul]:pl-6 [&_ol]:pl-6 [&_li]:leading-relaxed",
        "[&_table]:w-full [&_table]:text-left [&_table]:text-sm",
        "[&_th]:border-b [&_th]:p-3 [&_th]:font-medium",
        "[&_td]:border-b [&_td]:p-3 [&_td]:align-top [&_td]:text-muted-foreground",
        className,
      )}
      {...props}
    >
      {children}
    </div>
  );
}
