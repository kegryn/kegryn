import "server-only";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const directory = join(process.cwd(), "lib", "brand", "assets");

export function brandFonts() {
  return [
    { name: "Instrument Sans", data: readFileSync(join(directory, "InstrumentSans-Regular.ttf")), weight: 400 as const, style: "normal" as const },
    { name: "Instrument Sans", data: readFileSync(join(directory, "InstrumentSans-SemiBold.ttf")), weight: 600 as const, style: "normal" as const },
  ];
}
