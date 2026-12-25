export interface ChangelogEntry {
  date: string;
  title: string;
  summary: string;
  changes: string[];
}

export const changelog: ChangelogEntry[] = [
  {
    date: "2026-12-25",
    title: "Public website",
    summary:
      "Architecture, security, pricing and comparison pages are now available.",
    changes: [
      "Architecture overview with provider integrations and runtime details.",
      "Security overview covering call-bound authorization, data protection and infrastructure sovereignty.",
      "Plans, metered usage rates and plan comparison.",
      "Comparisons with managed voice platforms and open-source frameworks.",
      "Legal documentation, including terms, privacy, DPA, cookie policy and subprocessor list.",
    ],
  },
  {
    date: "2026-12-22",
    title: "Plan entitlements and paid concurrency",
    summary:
      "Plan limits were revised and paid concurrency is available through Paddle billing.",
    changes: [
      "Updated plan entitlements for concurrency and included usage.",
      "Added paid concurrency sessions to eligible plans.",
    ],
  },
  {
    date: "2026-12-19",
    title: "Runtime privacy and session hardening",
    summary: "The voice runtime received privacy and reliability improvements.",
    changes: [
      "Hardened audio handling, worker execution and voice privacy.",
      "Improved session lifecycle and bounded inference concurrency.",
    ],
  },
  {
    date: "2026-12-14",
    title: "Billing and subscriptions",
    summary:
      "Billing runs on Paddle as Merchant of Record, with usage enforcement.",
    changes: [
      "Added Paddle Billing, subscriptions and usage enforcement.",
      "Added billing APIs for plans, usage and transactions.",
    ],
  },
  {
    date: "2026-12-13",
    title: "Tool authorization and telemetry",
    summary:
      "Runtime tool authorization is complete and services report telemetry.",
    changes: [
      "Completed runtime tool provisioning and authorization.",
      "Added telemetry collection from the Go services and Python runtime.",
    ],
  },
  {
    date: "2026-12-11",
    title: "Organization-owned audio storage",
    summary: "Recordings can be stored in an organization-owned S3 bucket.",
    changes: [
      "Added organization-owned S3 recording storage.",
      "Required Ed25519 and ML-DSA-65 signatures for console identity assertions.",
    ],
  },
];
