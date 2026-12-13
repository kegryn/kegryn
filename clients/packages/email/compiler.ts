import { type ComponentType, createElement } from "react";
import { render } from "react-email";

type Fields = Record<string, string>;

export async function compile(
  name: string,
  component: ComponentType<Fields>,
  metadata: unknown,
) {
  const { fields, subject } = validateMetadata(name, metadata);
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
  let html = await render(createElement(component, props));
  if (html.includes("{{") || html.includes("}}")) {
    throw new Error(`Unexpected template delimiters in ${name}`);
  }
  for (const [marker, field] of replacements) {
    if (!html.includes(marker)) {
      throw new Error(`Missing field ${field} in ${name}`);
    }
    html = html.replaceAll(marker, field);
  }
  if (/KEGRYNFIELD/i.test(html)) {
    throw new Error(`Unresolved marker in ${name}`);
  }
  return `{{define "subject"}}${subject}{{end}}\n{{define "body"}}\n${html}\n{{end}}\n`;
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
