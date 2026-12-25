import { Section } from "@/components/layout/section";

export function Results() {
  return (
    <Section title="Results" className="border-t">
      <div className="rounded-lg border bg-card p-6">
        <p className="font-medium">No published benchmarks</p>
        <p className="mt-2 text-muted-foreground">
          Results will be listed with their methodology and runtime version once
          measurements are available and reviewed.
        </p>
      </div>
    </Section>
  );
}
