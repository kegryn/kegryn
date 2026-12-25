import { Chapter } from "@/components/layout/chapter";

export function Design() {
  return (
    <Chapter index="03" name="Design" title="Precision in every detail.">
      <p className="max-w-2xl text-lg text-muted-foreground">
        From API ergonomics to operational interfaces, our aim is to make
        complex systems understandable.
      </p>
      <div className="grid gap-4 md:grid-cols-2">
        <div className="flex aspect-square items-center justify-center bg-card p-8">
          <span className="text-display font-medium">Kegryn</span>
        </div>
        <div className="flex aspect-square items-center bg-foreground p-8 text-background">
          <p className="text-title font-medium">
            Intelligence. With boundaries.
          </p>
        </div>
      </div>
    </Chapter>
  );
}
