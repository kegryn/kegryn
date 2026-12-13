import { mkdir, rm, writeFile } from "node:fs/promises";
import { resolve } from "node:path";
import { type ComponentType, createElement } from "react";
import { render } from "react-email";
import {
  AccountDeletion,
  OrganizationInvitation,
  RuntimeUnavailable,
  SecurityAlert,
  StorageUnavailable,
  WebhookDisabled,
} from "./index";

const output = resolve(import.meta.dir, "out");

async function compile<P extends { [K in keyof P]: string }>(
  name: string,
  component: ComponentType<P>,
  fields: { [K in keyof P]: string },
  subject: string,
) {
  const props = {} as P;
  const replacements: [string, string][] = [];
  for (const key of Object.keys(fields) as (keyof P & string)[]) {
    const marker = `KEGRYNFIELD${key.toUpperCase()}END`;
    const value = key.endsWith("Url")
      ? `https://example.invalid/${marker}`
      : marker;
    props[key] = value as P[typeof key];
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
    text: substitute(plain) + "\n",
  };
}

const artifacts = await Promise.all([
  compile(
    "account-deletion",
    AccountDeletion,
    { name: "Name", deletedAt: "DeletedAt" },
    "Account deletion confirmed",
  ),
  compile(
    "organization-invitation",
    OrganizationInvitation,
    {
      organization: "Organization",
      inviter: "Inviter",
      role: "Role",
      acceptUrl: "AcceptURL",
      expiry: "Expiry",
    },
    "You’re invited to join {{.Organization}} on Kegryn",
  ),
  compile(
    "runtime-unavailable",
    RuntimeUnavailable,
    {
      organization: "Organization",
      runtime: "Runtime",
      detectedAt: "DetectedAt",
      runtimeUrl: "RuntimeURL",
    },
    "Runtime unavailable",
  ),
  compile(
    "security-alert",
    SecurityAlert,
    {
      organization: "Organization",
      event: "Event",
      detectedAt: "DetectedAt",
      securityUrl: "SecurityURL",
    },
    "Security alert",
  ),
  compile(
    "storage-unavailable",
    StorageUnavailable,
    {
      organization: "Organization",
      storage: "Storage",
      detectedAt: "DetectedAt",
      storageUrl: "StorageURL",
    },
    "Storage integration unavailable",
  ),
  compile(
    "webhook-disabled",
    WebhookDisabled,
    {
      organization: "Organization",
      endpointName: "EndpointName",
      disabledAt: "DisabledAt",
      reason: "Reason",
      webhookUrl: "WebhookURL",
    },
    "Webhook endpoint disabled",
  ),
]);

await rm(output, { recursive: true, force: true });
await mkdir(output, { recursive: true });
for (const artifact of artifacts) {
  await writeFile(resolve(output, `${artifact.name}.html`), artifact.html);
  await writeFile(resolve(output, `${artifact.name}.txt`), artifact.text);
}
