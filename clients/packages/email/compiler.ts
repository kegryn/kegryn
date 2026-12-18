import { type ComponentType, createElement } from "react";
import { render } from "react-email";

type Fields = Record<string, string>;

export async function compile<P extends object>(
  component: ComponentType<P>,
  fields: Record<keyof NoInfer<P>, string>,
) {
  const name = component.name;
  const props: Fields = {};
  const replacements: [string, string][] = [];
  for (const key of Object.keys(fields).sort() as (keyof P & string)[]) {
    if (!/^[A-Z][A-Za-z0-9]*$/.test(fields[key]))
      throw new Error(`Invalid Go field: ${fields[key]}`);
    const marker = `KEGRYNFIELD${replacements.length}END`;
    const value = key.endsWith("Url")
      ? `https://example.invalid/${marker}`
      : marker;
    props[key] = value;
    replacements.push([value, `{{.${fields[key]}}}`]);
  }
  const element = createElement(component, props as P);
  const [html, text] = await Promise.all([
    render(element),
    render(element, { plainText: true }),
  ]);
  return { html: bind(html), text: bind(text) };

  function bind(html: string) {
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
    return html;
  }
}
