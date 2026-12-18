import { mkdir, rm, writeFile } from "node:fs/promises";
import { resolve } from "node:path";
import { templates } from "./worker";

const output = resolve(import.meta.dirname, "out");
const artifacts = await Promise.all(
  Object.entries(templates).map(async ([name, result]) => ({
    name,
    ...(await result),
  })),
);
await rm(output, { recursive: true, force: true });
await mkdir(output, { recursive: true });
for (const { name, html, text } of artifacts) {
  await writeFile(resolve(output, `${name}.html`), html);
  await writeFile(resolve(output, `${name}.txt`), text);
}
