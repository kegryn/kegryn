import { mkdir, readdir, rm, writeFile } from "node:fs/promises";
import { basename, resolve } from "node:path";
import { compile } from "./compiler";

const output = resolve(import.meta.dirname, "out");
const emails = resolve(import.meta.dirname, "emails");

// Console templates in emails/console are rendered directly by Better Auth.
const filenames = (await readdir(emails, { withFileTypes: true }))
  .filter((entry) => entry.isFile() && entry.name.endsWith(".tsx"))
  .map((entry) => entry.name)
  .sort();

if (filenames.length === 0) {
  throw new Error("No email templates found");
}

const artifacts = new Map<string, string>();
for (const filename of filenames) {
  const name = basename(filename, ".tsx");
  if (!/^[a-z][a-z0-9-]*$/.test(name)) {
    throw new Error(`Invalid template filename: ${filename}`);
  }

  try {
    const module = await import(resolve(emails, filename));
    if (typeof module.default !== "function") {
      throw new Error("Missing default email component");
    }
    artifacts.set(name, await compile(name, module.default, module.metadata));
  } catch (error) {
    throw new Error(`Failed to compile ${filename}`, { cause: error });
  }
}

await rm(output, { recursive: true, force: true });
await mkdir(output, { recursive: true });
for (const [name, html] of artifacts) {
  await writeFile(resolve(output, `${name}.html`), html);
}
