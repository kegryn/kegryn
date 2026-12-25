import type { ReactNode } from "react";
import { Section } from "./section";

type ChapterProps = {
  index: string;
  name: string;
  title: string;
  children: ReactNode;
};

export function Chapter({ index, name, title, children }: ChapterProps) {
  return (
    <Section className="border-t">
      <header className="grid gap-stack lg:grid-cols-[1fr_2fr]">
        <p className="font-mono text-sm text-muted-foreground">
          {index} / {name}
        </p>
        <h2 className="text-title font-medium">{title}</h2>
      </header>
      {children}
    </Section>
  );
}
