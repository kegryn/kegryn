import { cn } from "@kegryn/ui/lib/utils";
import type { ComponentProps } from "react";

export function ArticleLayout({
  className,
  children,
  ...props
}: ComponentProps<"div">) {
  return (
    <div
      className={cn(
        "mx-auto w-full min-w-0 max-w-2xl py-section",
        "[&_article]:flex [&_article]:flex-col [&_article]:gap-10",
        "[&_article>header]:flex [&_article>header]:flex-col [&_article>header]:gap-3 [&_article>header]:border-b [&_article>header]:pb-6",
        "[&_h1]:text-title [&_h1]:font-semibold",
        "[&_h2]:text-heading [&_h2]:font-medium",
        "[&_h3]:text-lg [&_h3]:font-medium",
        "[&_section]:flex [&_section]:min-w-0 [&_section]:flex-col [&_section]:gap-stack",
        "[&_p]:leading-relaxed [&_p]:text-muted-foreground [&_p]:wrap-break-word",
        "[&_article>header>p]:text-sm",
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
