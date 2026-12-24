import type { Comparison } from "./types";

export const vapi = {
  name: "Vapi",
  category: "managed",
  description: "Flexible voice orchestration",
  overview:
    "Vapi focuses on composing voice agents and provider integrations. Kegryn focuses on the authorization boundary between an agent and sensitive business systems.",
  sections: [
    {
      title: "Architecture",
      body: "Vapi provides managed voice orchestration with interchangeable speech and language models, including customer-supplied provider credentials.",
    },
    {
      title: "Pricing and runtime economics",
      body: "Usage-only hosting is $0.05/min, excluding model and transport costs. Optional support packages and additional concurrency affect the bill.",
    },
    {
      title: "Security and data ownership",
      body: "Vapi offers zero data retention with paid success packages. Compare retention settings and tool credential scope rather than assuming that either platform lacks security controls.",
    },
    {
      title: "Deployment trade-offs",
      body: "Vapi is attractive for managed orchestration and model integrations; Kegryn targets teams that want separately owned infrastructure and call-bound tool identity.",
    },
  ],
  sources: [
    "https://vapi.ai/pricing",
    "https://docs.vapi.ai/faq",
    "https://kegryn.com/pricing",
  ],
} satisfies Comparison;
