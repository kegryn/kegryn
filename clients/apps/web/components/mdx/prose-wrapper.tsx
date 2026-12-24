import { cn } from "@kegryn/ui/lib/utils";
import type { ComponentProps } from "react";

export function ProseWrapper({ className, ...props }: ComponentProps<"div">) {
  return (
    <div
      className={cn(
        "min-w-0 [&_p]:leading-relaxed [&_p]:text-muted-foreground",
        "[&_h2]:text-heading [&_h2]:font-medium [&_h3]:text-lg [&_h3]:font-medium",
        "[&_a]:underline [&_a]:underline-offset-4 [&_ul]:list-disc [&_ol]:list-decimal [&_ul]:pl-6 [&_ol]:pl-6",
        "[&_pre]:overflow-x-auto [&_pre]:rounded-lg [&_pre]:border [&_pre]:bg-card [&_pre]:p-4 [&_code]:text-sm",
        "[&_blockquote]:border-l [&_blockquote]:pl-4 [&_img]:rounded-lg [&_hr]:border-border",
        className,
      )}
      {...props}
    />
  );
}
