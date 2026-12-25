import { passage } from "../lib/brand";
import { cn } from "../lib/utils";

export function BrandMark({ className }: { className?: string }) {
  return (
    <svg
      aria-hidden="true"
      focusable="false"
      viewBox="0 0 100 100"
      className={cn("size-[1.2em] shrink-0", className)}
      fill="currentColor"
    >
      <path d={passage} />
    </svg>
  );
}

export function BrandLogo({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-[0.25em] font-semibold tracking-tight", className)}>
      <BrandMark />
      <span>Kegryn</span>
    </span>
  );
}
