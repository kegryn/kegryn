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
      <path d="M10 12H37V29H27V71H37V88H10Z M63 12H90V88H63V71H73V29H63Z M37 42H63V58H37Z" />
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
