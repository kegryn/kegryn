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
  const rows = [
    [
      "Architecture",
      "Telephony runtime with call-bound authorization",
      comparison.sections.find((section) => section.title === "Architecture")
        ?.body,
    ],
    [
      "Pricing model",
      "Platform subscription and metered runtime and token usage",
      comparison.sections.find(
        (section) => section.title === "Pricing and runtime economics",
      )?.body,
    ],
    [
      "Deployment focus",
      "Separately owned infrastructure and task-scoped identity",
      comparison.description,
    ],
  ];
  return (
    <div className="min-w-0 rounded-lg border">
      <Table className="min-w-[36rem] table-fixed">
        <TableHeader>
          <TableRow>
            <TableHead scope="col" className="w-1/5">
              Dimension
            </TableHead>
            <TableHead scope="col">Kegryn</TableHead>
            <TableHead scope="col">{comparison.name}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map(([label, kegryn, competitor]) => (
            <TableRow key={label}>
              <TableHead
                scope="row"
                className="h-auto whitespace-normal align-top py-3"
              >
                {label}
              </TableHead>
              <TableCell className="whitespace-normal align-top">
                {kegryn}
              </TableCell>
              <TableCell className="whitespace-normal align-top">
                {competitor}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}
