export type Comparison = {
  name: string;
  category: "managed" | "framework";
  description: string;
  overview: string;
  sections: { title: string; body: string }[];
  sources: string[];
};

export const comparisons = {
  "vapi": {
    "name": "Vapi",
    "category": "managed",
    "description": "Flexible voice orchestration",
    "overview": "Vapi focuses on composing voice agents and provider integrations. Kegryn focuses on the authorization boundary between an agent and sensitive business systems.",
    "sections": [
      {
        "title": "Architecture",
        "body": "Vapi provides managed voice orchestration with interchangeable speech and language models, including customer-supplied provider credentials."
      },
      {
        "title": "Pricing and runtime economics",
        "body": "Usage-only hosting is $0.05/min, excluding model and transport costs. Optional support packages and additional concurrency affect the bill."
      },
      {
        "title": "Security and data ownership",
        "body": "Vapi offers zero data retention with paid success packages. Compare retention settings and tool credential scope rather than assuming that either platform lacks security controls."
      },
      {
        "title": "Deployment trade-offs",
        "body": "Vapi is attractive for managed orchestration and model integrations; Kegryn targets teams that want separately owned infrastructure and call-bound tool identity."
      }
    ],
    "sources": [
      "https://vapi.ai/pricing",
      "https://docs.vapi.ai/faq",
      "https://kegryn.com/pricing"
    ]
  },
  "retell": {
    "name": "Retell AI",
    "category": "managed",
    "description": "Managed voice agent deployment",
    "overview": "Retell focuses on managed agent deployment. Kegryn focuses on teams that need control over infrastructure and authorization of real-world actions.",
    "sections": [
      {
        "title": "Architecture",
        "body": "Retell provides managed voice agents with custom telephony support and configurable model and voice choices."
      },
      {
        "title": "Pricing and runtime economics",
        "body": "Retell lists voice infrastructure at $0.055/min, with model, voice and optional feature charges. Its published PII removal add-on is $0.01/min; custom telephony carrier costs remain separate."
      },
      {
        "title": "Security and data ownership",
        "body": "Kegryn lists always-on PII redaction and customer-owned storage on paid plans. Evaluate redaction coverage, retention and tool authorization independently; redaction is not equivalent to zero retention."
      },
      {
        "title": "Deployment trade-offs",
        "body": "Retell suits teams seeking managed agent deployment; Kegryn targets teams prioritizing provider ownership and runtime identity."
      }
    ],
    "sources": [
      "https://www.retellai.com/pricing",
      "https://www.retellai.com/pricing-calculator",
      "https://kegryn.com/pricing"
    ]
  },
  "bland": {
    "name": "Bland AI",
    "category": "managed",
    "description": "Managed voice automation",
    "overview": "Bland offers managed voice automation. Kegryn focuses on separately owned provider infrastructure and task-scoped authorization.",
    "sections": [
      {
        "title": "Architecture",
        "body": "Bland offers a managed voice platform with its own model stack and support for customer telephony."
      },
      {
        "title": "Pricing and runtime economics",
        "body": "Start costs $0.14/min with no monthly platform fee; Build costs $0.12/min plus $299/month. These rates include speech recognition, language model and speech synthesis; telephony is separate."
      },
      {
        "title": "Security and data ownership",
        "body": "Bland offers enterprise isolation and security controls. Kegryn lists call-bound identity and PII redaction; compare actual data flows and authorization requirements."
      },
      {
        "title": "Deployment trade-offs",
        "body": "Bland bundles model operations, reducing integration work. Kegryn separates model selection and billing, giving teams more responsibility for provider integration."
      }
    ],
    "sources": [
      "https://www.bland.ai/pricing",
      "https://www.bland.ai/ai-information",
      "https://kegryn.com/pricing"
    ]
  },
  "livekit": {
    "name": "LiveKit Agents",
    "category": "framework",
    "description": "Real-time agent infrastructure",
    "overview": "LiveKit offers real-time agent infrastructure and deployment flexibility. Kegryn focuses on integrating telephony with action-level authorization.",
    "sections": [
      {
        "title": "Architecture",
        "body": "LiveKit Agents is an open-source framework for real-time audio, video and text agents. It supports SIP telephony, self-hosted servers and managed cloud deployment."
      },
      {
        "title": "Pricing and runtime economics",
        "body": "LiveKit Cloud meters agent session time and other resources. Self-hosting shifts costs to compute, networking, operations and model providers; a framework license is not a complete deployment cost."
      },
      {
        "title": "Security and data ownership",
        "body": "Compare room access controls, application tool authorization, recording policies and PII handling. Kegryn lists call-bound identity and scoped ephemeral tokens; room access and tool authorization solve different problems."
      },
      {
        "title": "Deployment trade-offs",
        "body": "LiveKit suits code-first multimodal applications and teams seeking deployment control. Kegryn targets telephony runtime and identity requirements."
      }
    ],
    "sources": [
      "https://docs.livekit.io/agents/",
      "https://docs.livekit.io/deploy/admin/quotas-and-limits/",
      "https://kegryn.com/pricing"
    ]
  },
  "pipecat": {
    "name": "Pipecat",
    "category": "framework",
    "description": "Composable agent pipelines",
    "overview": "Pipecat offers composable agent pipelines. Kegryn focuses on a packaged telephony runtime and authorization boundary.",
    "sections": [
      {
        "title": "Architecture",
        "body": "Pipecat is an open-source Python framework for composing AI services, network transports and audio processing. It supports phone agents and self-hosted or cloud deployment."
      },
      {
        "title": "Pricing and runtime economics",
        "body": "The BSD-2 licensed framework is free to use. Budget separately for hosting, transport, model providers, storage and operational engineering."
      },
      {
        "title": "Security and data ownership",
        "body": "Application teams should evaluate tool authorization, data retention and redaction in their chosen stack. Kegryn lists call-bound identity, ephemeral token minting and PII redaction as runtime features."
      },
      {
        "title": "Deployment trade-offs",
        "body": "Pipecat suits teams wanting custom pipeline logic and transport flexibility. Kegryn targets teams seeking a packaged telephony runtime and identity layer."
      }
    ],
    "sources": [
      "https://docs.pipecat.ai/pipecat/get-started/introduction",
      "https://kegryn.com/pricing"
    ]
  }
} satisfies Record<string, Comparison>;

export const sharedSections = [
  {
    "title": "Zero standing agent credentials",
    "body": "Kegryn is designed to verify live call state, evaluate authorization policy and issue short-lived, task-scoped credentials for permitted tool invocations. The model proposes an action; authorization is a separate decision."
  },
  {
    "title": "Infrastructure sovereignty",
    "body": "Bring your own SIP carrier, models and S3-compatible audio storage (on paid plans). Provider ownership does not by itself guarantee data residency or regulatory compliance."
  },
  {
    "title": "Production privacy and telephony",
    "body": "Kegryn lists native 8 kHz VAD and always-on PII redaction across plans. These features do not establish a latency advantage or compliance certification."
  },
  {
    "title": "Kegryn cost model",
    "body": "Kegryn Core is listed at $99/month with $70 in non-rolling usage credit, $0.03 per runtime minute and $0.001 per minted token. At 10,000 minutes and 10,000 tokens, metered usage is $310 and the platform bill is $339 after credit, excluding taxes, concurrency add-ons and external carrier, model and storage costs. This is illustrative, not an equivalent all-in competitor quote."
  }
];
