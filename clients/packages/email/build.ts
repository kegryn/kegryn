import { mkdir, readdir, rm, writeFile } from "node:fs/promises";
import { basename, resolve } from "node:path";
import { type ComponentType, createElement } from "react";
import { render } from "react-email";

const output = resolve(import.meta.dir, "out");
const emails = resolve(import.meta.dir, "emails");

type Fields = Record<string, string>;

async function compile(
  name: string,
  component: ComponentType<Fields>,
  fields: Fields,
  subject: string,
) {
  const props: Fields = {};
  const replacements: [string, string][] = [];
  for (const key of Object.keys(fields).sort()) {
    const marker = `KEGRYNFIELD${replacements.length}END`;
    const value = key.endsWith("Url")
      ? `https://example.invalid/${marker}`
      : marker;
    props[key] = value;
    replacements.push([value, `{{.${fields[key]}}}`]);
  }
  const element = createElement(component, props);
  const html = await render(element);
  const plain = await render(element, { plainText: true });
  function substitute(source: string) {
    if (source.includes("{{") || source.includes("}}")) {
      throw new Error(`Unexpected template delimiters in ${name}`);
    }
    for (const [marker, field] of replacements) {
      if (!source.includes(marker)) {
        throw new Error(`Missing field ${field} in ${name}`);
      }
      source = source.replaceAll(marker, field);
    }
    if (/KEGRYNFIELD/i.test(source)) {
      throw new Error(`Unresolved marker in ${name}`);
    }
    return source;
  }
  return {
    name,
    html: `{{define "subject"}}${subject}{{end}}\n{{define "body"}}\n${substitute(html)}\n{{end}}\n`,
    text: `${substitute(plain)}\n`,
  };
}

function validateMetadata(name: string, value: unknown) {
  if (!value || typeof value !== "object") {
    throw new Error(`Missing metadata in ${name}`);
  }
  const { subject, fields } = value as {
    subject?: unknown;
    fields?: unknown;
  };
  if (
    typeof subject !== "string" ||
    !subject.trim() ||
    /[\r\n]/.test(subject) ||
    subject.includes("\0") ||
    !fields ||
    typeof fields !== "object" ||
    Array.isArray(fields)
  ) {
    throw new Error(`Invalid metadata in ${name}`);
  }

  const mapping = Object.entries(fields);
  if (
    mapping.length === 0 ||
    mapping.some(
      ([key, field]) =>
        !/^[a-z][a-zA-Z0-9]*$/.test(key) ||
        typeof field !== "string" ||
        !/^[A-Z][a-zA-Z0-9]*$/.test(field),
    ) ||
    new Set(mapping.map(([, field]) => field)).size !== mapping.length
  ) {
    throw new Error(`Invalid field mapping in ${name}`);
  }

  const allowed = new Set(mapping.map(([, field]) => field));
  const remainder = subject.replace(
    /\{\{\.([A-Z][a-zA-Z0-9]*)\}\}/g,
    (_, field) => {
      if (!allowed.has(field)) {
        throw new Error(`Unknown subject field in ${name}: ${field}`);
      }
      return "";
    },
  );
  if (remainder.includes("{{") || remainder.includes("}}")) {
    throw new Error(`Invalid subject template in ${name}`);
  }

  return { subject, fields: fields as Fields };
}

const filenames = (await readdir(emails, { withFileTypes: true }))
  .filter((entry) => entry.isFile() && entry.name.endsWith(".tsx"))
  .map((entry) => entry.name)
  .sort();

if (filenames.length === 0) {
  throw new Error("No email templates found");
}

const artifacts: Awaited<ReturnType<typeof compile>>[] = [];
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
    const { fields, subject } = validateMetadata(name, module.metadata);
    artifacts.push(await compile(name, module.default, fields, subject));
  } catch (error) {
    throw new Error(`Failed to compile ${filename}`, { cause: error });
  }
}

await rm(output, { recursive: true, force: true });
await mkdir(output, { recursive: true });
for (const artifact of artifacts) {
  await writeFile(resolve(output, `${artifact.name}.html`), artifact.html);
  await writeFile(resolve(output, `${artifact.name}.txt`), artifact.text);
}
