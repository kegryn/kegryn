import type { Comparison } from "./types";

export const bland = {
  name: "Bland AI",
  category: "managed",
  description: "Managed voice automation",
  overview:
    "Bland offers managed voice automation. Kegryn focuses on separately owned provider infrastructure and task-scoped authorization.",
  sections: [
    {
      title: "Architecture",
      body: "Bland offers a managed voice platform with its own model stack and support for customer telephony.",
    },
    {
      title: "Pricing and runtime economics",
      body: "Start costs $0.14/min with no monthly platform fee; Build costs $0.12/min plus $299/month. These rates include speech recognition, language model and speech synthesis; telephony is separate.",
    },
    {
      title: "Security and data ownership",
      body: "Bland offers enterprise isolation and security controls. Kegryn lists call-bound identity and PII redaction; compare actual data flows and authorization requirements.",
    },
    {
      title: "Deployment trade-offs",
      body: "Bland bundles model operations, reducing integration work. Kegryn separates model selection and billing, giving teams more responsibility for provider integration.",
    },
  ],
  sources: [
    "https://www.bland.ai/pricing",
    "https://www.bland.ai/ai-information",
    "https://kegryn.com/pricing",
  ],
} satisfies Comparison;
