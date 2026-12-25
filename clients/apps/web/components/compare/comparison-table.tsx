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
    <div className="min-w-0 rounded-lg border">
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
  );
}
