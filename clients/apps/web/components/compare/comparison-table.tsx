import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@kegryn/ui/components/table";
import type { Comparison } from "@/lib/comparisons/types";

export function ComparisonTable({ comparison }: { comparison: Comparison }) {
  return (
    <>
      <div className="flex flex-col gap-4 md:hidden">
        {comparison.rows.map((row) => (
          <section key={row.label} className="rounded-lg border p-4">
            <h2 className="font-medium">{row.label}</h2>
            <dl className="mt-3 flex flex-col gap-3 text-sm">
              <div>
                <dt className="text-xs font-medium text-muted-foreground">
                  Kegryn
                </dt>
                <dd className="mt-1 leading-relaxed">{row.kegryn}</dd>
              </div>
              <div className="border-t pt-3">
                <dt className="text-xs font-medium text-muted-foreground">
                  {comparison.name}
                </dt>
                <dd className="mt-1 leading-relaxed">{row.competitor}</dd>
              </div>
            </dl>
          </section>
        ))}
      </div>
      <div className="hidden min-w-0 overflow-x-auto rounded-lg border md:block">
        <Table className="min-w-[48rem] table-fixed">
          <TableHeader>
            <TableRow>
              <TableHead scope="col" className="w-1/6">
                Dimension
              </TableHead>
              <TableHead scope="col">Kegryn</TableHead>
              <TableHead scope="col">{comparison.name}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {comparison.rows.map((row) => (
              <TableRow key={row.label}>
                <TableHead
                  scope="row"
                  className="h-auto whitespace-normal align-top py-3"
                >
                  {row.label}
                </TableHead>
                <TableCell className="whitespace-normal align-top">
                  {row.kegryn}
                </TableCell>
                <TableCell className="whitespace-normal align-top">
                  {row.competitor}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </>
  );
}
