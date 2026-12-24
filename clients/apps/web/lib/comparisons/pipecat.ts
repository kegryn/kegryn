import type { Comparison } from "./types";

export const pipecat = {
  name: "Pipecat",
  category: "framework",
  description: "Composable agent pipelines",
  overview:
    "Pipecat offers composable agent pipelines. Kegryn focuses on a packaged telephony runtime and authorization boundary.",
  sections: [
    {
      title: "Architecture",
      body: "Pipecat is an open-source Python framework for composing AI services, network transports and audio processing. It supports phone agents and self-hosted or cloud deployment.",
    },
    {
      title: "Pricing and runtime economics",
      body: "The BSD-2 licensed framework is free to use. Budget separately for hosting, transport, model providers, storage and operational engineering.",
    },
    {
      title: "Security and data ownership",
      body: "Application teams should evaluate tool authorization, data retention and redaction in their chosen stack. Kegryn lists call-bound identity, ephemeral token minting and PII redaction as runtime features.",
    },
    {
      title: "Deployment trade-offs",
      body: "Pipecat suits teams wanting custom pipeline logic and transport flexibility. Kegryn targets teams seeking a packaged telephony runtime and identity layer.",
    },
  ],
  sources: [
    "https://docs.pipecat.ai/pipecat/get-started/introduction",
    "https://kegryn.com/pricing",
  ],
} satisfies Comparison;
