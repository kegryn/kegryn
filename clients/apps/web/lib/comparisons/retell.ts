import type { Comparison } from "./types";

export const retell = {
  name: "Retell AI",
  category: "managed",
  description: "Managed voice agent deployment",
  overview:
    "Retell focuses on managed agent deployment. Kegryn focuses on teams that need control over infrastructure and authorization of real-world actions.",
  sections: [
    {
      title: "Architecture",
      body: "Retell provides managed voice agents with custom telephony support and configurable model and voice choices.",
    },
    {
      title: "Pricing and runtime economics",
      body: "Retell lists voice infrastructure at $0.055/min, with model, voice and optional feature charges. Its published PII removal add-on is $0.01/min; custom telephony carrier costs remain separate.",
    },
    {
      title: "Security and data ownership",
      body: "Kegryn lists always-on PII redaction and customer-owned storage on paid plans. Evaluate redaction coverage, retention and tool authorization independently; redaction is not equivalent to zero retention.",
    },
    {
      title: "Deployment trade-offs",
      body: "Retell suits teams seeking managed agent deployment; Kegryn targets teams prioritizing provider ownership and runtime identity.",
    },
  ],
  sources: [
    "https://www.retellai.com/pricing",
    "https://www.retellai.com/pricing-calculator",
    "https://kegryn.com/pricing",
  ],
} satisfies Comparison;
