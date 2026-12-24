import { cn } from "@kegryn/ui/lib/utils";
import type { ComponentProps, ReactNode } from "react";

type SectionProps = Omit<ComponentProps<"section">, "title"> & {
  title?: string;
  description?: string;
  actions?: ReactNode;
  compact?: boolean;
};

export function Section({
  title,
  description,
  actions,
  compact = false,
  className,
  children,
  ...props
}: SectionProps) {
  return (
    <section
      className={cn(
        "flex min-w-0 flex-col gap-stack",
        compact ? "py-8 md:py-12" : "py-section",
        className,
      )}
      {...props}
    >
      {(title || description || actions) && (
        <div className="flex flex-col gap-3">
          {title && <h2 className="text-heading font-medium">{title}</h2>}
          {description && (
            <p className="max-w-2xl leading-relaxed text-muted-foreground">
              {description}
            </p>
          )}
          {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
        </div>
      )}
      {children}
    </section>
  );
}
