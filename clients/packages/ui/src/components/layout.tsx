import { cn } from "@kegryn/ui/lib/utils";
import type { ComponentProps } from "react";

const widths = {
  compact: "max-w-lg",
  reading: "max-w-3xl",
  wide: "max-w-7xl",
};

function Container({
  width = "wide",
  className,
  ...props
}: ComponentProps<"div"> & { width?: keyof typeof widths }) {
  return (
    <div
      data-slot="container"
      className={cn(
        "mx-auto w-full min-w-0 px-gutter",
        widths[width],
        className,
      )}
      {...props}
    />
  );
}

function Grid({ className, ...props }: ComponentProps<"div">) {
  return (
    <div
      data-slot="grid"
      className={cn(
        "grid grid-cols-[repeat(auto-fit,minmax(min(100%,18rem),1fr))] gap-stack *:min-w-0",
        className,
      )}
      {...props}
    />
  );
}

export { Container, Grid };
