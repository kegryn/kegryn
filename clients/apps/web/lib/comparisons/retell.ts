import type { Comparison } from "./types";

export const retell = {
  name: "Retell AI",
  category: "managed",
  description: "Managed voice agent deployment",
  overview:
    "Retell focuses on managed voice agent deployment with pay-as-you-go component pricing. Kegryn focuses on teams that need control over carrier, model and storage accounts and authorization of real-world actions.",
  rows: [
    {
      label: "Architecture",
      kegryn:
        "Telephony runtime with a separate authorization boundary. The model proposes an action and policy decides.",
      competitor:
        "Managed voice agents with configurable language model, voice and telephony options for inbound and outbound phone calls.",
    },
    {
      label: "Telephony",
      kegryn:
        "Bring your own SIP carrier (BYOC) for inbound and outbound calls. Telephony-native VAD supports 8 kHz and 16 kHz audio inputs.",
      competitor:
        "Bring your own SIP trunk or custom telephony at no Retell telephony charge, with carrier costs separate. Managed Twilio telephony costs $0.015/min for US numbers.",
    },
    {
      label: "Models and voices",
      kegryn:
        "Bring your own model providers (BYOM). Speech, language and voice providers are selected and billed separately. Capabilities vary by provider.",
      competitor:
        "Itemized per-minute rates. Voice infrastructure is $0.055/min, platform voices start at $0.015/min and ElevenLabs voices cost more. Language models are priced by model.",
    },
    {
      label: "Pricing model",
      kegryn:
        "Monthly platform fee plus metered runtime minutes and minted tokens. Plans range from $0 Sandbox to custom Sovereign. Core ($99/mo) includes $70 in monthly runtime credit and Shield ($499/mo) includes $375. Runtime is $0.03/min and tokens cost $0.001 each. BYOC and BYOM costs stay with your providers.",
      competitor:
        "Pay as you go with no published monthly platform fee. Voice infrastructure is $0.055/min plus voice, language model and telephony. All-in voice agents start at $0.07/min.",
    },
    {
      label: "Authorization",
      kegryn:
        "Call-bound identity. The runtime verifies live call state, evaluates policy and mints short-lived, task-scoped tokens for permitted tool calls.",
      competitor:
        "Agents can run tools and workflows defined in the platform. Confirm how credentials are stored and scoped for each call.",
    },
    {
      label: "Data and privacy",
      kegryn:
        "Always-on PII redaction on all plans. Audio storage in your own S3-compatible bucket on paid plans. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign.",
      competitor:
        "PII removal is a published add-on at $0.01/min. Review log retention, recording storage and data handling for the selected plan separately.",
    },
    {
      label: "Deployment",
      kegryn:
        "Managed runtime with customer-owned carrier, model and storage accounts. Storage is available on paid plans.",
      competitor:
        "Managed deployment with published component rates. Retell handles orchestration while model, voice and telephony remain configurable.",
    },
    {
      label: "Best fit",
      kegryn:
        "Teams that need a voice agent runtime and a separate authorization layer for real-world actions.",
      competitor:
        "Teams that want a managed voice agent platform with transparent per-component pricing.",
    },
  ],
  sections: [
    {
      title: "Architecture",
      body: "Retell provides managed voice agents with custom telephony support and configurable language model and voice choices. Agents can handle inbound and outbound calls, transfers and tool use in a hosted platform. Kegryn provides a telephony runtime with a separate authorization boundary, and it keeps carrier, model and storage accounts with the customer.",
    },
    {
      title: "Telephony",
      body: "Retell supports customer SIP trunks and custom telephony at no Retell telephony charge. Managed Twilio telephony costs $0.015/min for US numbers, and carrier minutes remain separate. Kegryn connects to your SIP carrier through BYOC, so carrier choice, numbers and PSTN minutes stay in your account. Both approaches leave carrier billing and number portability with the telephony provider.",
    },
    {
      title: "Pricing and runtime economics",
      body: "Retell uses pay as you go pricing with no published monthly platform fee. Voice infrastructure costs $0.055/min. Voices start at $0.015/min for platform and partner voices, and some ElevenLabs voices cost more. Language models are listed with per-minute rates by model, and telephony is billed separately. Retell quotes all-in voice agents from $0.07/min, with the total driven by the model, voice and telephony choices. New accounts get $10 in free credits and 20 concurrent calls are included on the self-serve plan. PII removal costs an additional $0.01/min. Retell also scales per-minute LLM charges above 4,000 input tokens per turn, in proportion to tokens divided by 4,000, whereas BYOM keeps model token billing directly with your provider.",
    },
    {
      title: "Security and data ownership",
      body: "Retell lists PII removal as an add-on at $0.01/min. Evaluate redaction coverage, log retention, recording storage and data handling for the selected plan independently. Redaction is not equivalent to zero retention. Kegryn lists always-on PII redaction on all plans and customer-owned audio storage on paid plans. Review the data processing terms of each provider and each carrier you connect.",
    },
    {
      title: "Authorization and tool access",
      body: "Retell agents can run tools and workflows configured in the platform. Teams should confirm where tool credentials are stored, how credentials are scoped to a call and how tool calls are logged. Kegryn separates the model decision from authorization. The runtime verifies live call state, evaluates policy and issues a short-lived, task-scoped token for a permitted tool invocation. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.",
    },
    {
      title: "Deployment trade-offs",
      body: "Retell suits teams seeking managed agent deployment with transparent component pricing. Kegryn targets teams prioritizing separately owned carrier, model and storage accounts and call-bound tool identity. Teams that choose Retell should review carrier ownership, model billing and retention settings before production use. Teams that choose Kegryn take on provider selection and integration for models and telephony.",
    },
  ],
  sources: [
    "https://www.retellai.com/pricing",
    "https://www.retellai.com/pricing-calculator",
    "https://docs.retellai.com/accounts/billing-exceptions",
    "https://www.retellai.com/blog/cloudtalk-alternatives",
    "https://kegryn.com/pricing",
  ],
} satisfies Comparison;
