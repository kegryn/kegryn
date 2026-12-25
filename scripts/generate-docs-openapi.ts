// Generate the public documentation contract from explicit navigation entries.
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dir, "..");
const read = (path: string) => JSON.parse(readFileSync(resolve(root, path), "utf8"));
const source = read("server/openapi.json");
const config = read("docs/docs.json");
const tab = config.navigation.tabs.find((tab: any) => tab.tab === "API Reference");
if (!tab) throw new Error("Missing API Reference tab");

const output: any = {
  openapi: source.openapi,
  info: source.info,
  paths: {},
  components: {
    securitySchemes: {
      organizationToken: source.components.securitySchemes.organizationToken,
    },
  },
};
const refs = new Set<string>();
const seen = new Set<string>();
function scan(value: any): void {
  if (!value || typeof value !== "object") return;
  if (typeof value.$ref === "string") refs.add(value.$ref);
  Object.values(value).forEach(scan);
}

for (const group of tab.groups) {
  for (const entry of group.pages) {
    const match = /^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|TRACE) (\/\S+)$/.exec(entry);
    if (!match) {
      if (entry === "api-reference/overview") continue;
      throw new Error("Invalid API navigation entry: " + entry);
    }
    if (seen.has(entry)) throw new Error("Duplicate operation: " + entry);
    seen.add(entry);
    const [, verb, path] = match;
    const method = verb.toLowerCase();
    const operation = source.paths[path]?.[method];
    if (!operation?.security?.some((security: any) => Object.hasOwn(security, "organizationToken") && Object.keys(security).length === 1)) {
      throw new Error("Missing bearer-authenticated operation: " + entry);
    }
    const published = { ...operation, security: [{ organizationToken: [] }] };
    (output.paths[path] ??= {})[method] = published;
    scan(published);
  }
}
if (!seen.size) throw new Error("Empty API allowlist");
for (const ref of refs) {
  const match = /^#\/components\/([^/]+)\/([^/]+)$/.exec(ref);
  if (!match) throw new Error("Unsupported reference: " + ref);
  const [, kind, name] = match;
  if (kind === "securitySchemes") throw new Error("Unexpected security reference: " + ref);
  const component = source.components[kind]?.[name];
  if (!component) throw new Error("Unresolved reference: " + ref);
  (output.components[kind] ??= {})[name] = component;
  scan(component);
}
const destination = resolve(root, "docs/openapi.json");
const generated = JSON.stringify(output, null, 2) + "\n";
if (process.argv.includes("--check")) {
  if (readFileSync(destination, "utf8") !== generated) {
    throw new Error("Public OpenAPI is stale; regenerate it.");
  }
} else {
  writeFileSync(destination, generated);
}
console.log("Public OpenAPI: " + seen.size + " operations");
