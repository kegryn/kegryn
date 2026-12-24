import Link from "next/link";
import type { Comparison } from "@/lib/comparisons/types";

export function ComparisonCard({
  slug,
  comparison,
}: {
  slug: string;
  comparison: Comparison;
}) {
  return (
    <Link
      href={`/compare/${slug}`}
      className="flex flex-col gap-3 rounded-lg border bg-card p-6 transition-colors hover:bg-muted"
    >
      <h3 className="text-heading font-medium">Kegryn vs. {comparison.name}</h3>
      <p className="text-muted-foreground">{comparison.description}</p>
      <span className="mt-auto text-sm font-medium">Read comparison →</span>
    </Link>
  );
}
