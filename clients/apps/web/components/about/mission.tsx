import { Chapter } from "@/components/layout/chapter";

export function Mission() {
  return (
    <Chapter
      index="01"
      name="Mission"
      title="Intelligence with accountability."
    >
      <div className="grid gap-stack lg:grid-cols-[1fr_2fr]">
        <div className="hidden lg:block" aria-hidden="true" />
        <div className="flex max-w-2xl flex-col gap-4 text-lg text-muted-foreground">
          <p>
            Voice agents are moving beyond conversation into business workflows.
            Connecting intelligence to the telephone network is only part of the
            challenge.
          </p>
          <p>
            Our mission is to make autonomous voice systems capable of taking
            meaningful actions within explicit boundaries, without giving up
            control of the underlying infrastructure.
          </p>
        </div>
      </div>
    </Chapter>
  );
}
