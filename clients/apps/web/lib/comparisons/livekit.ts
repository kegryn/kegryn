import type { Comparison } from "./types";

export const livekit = {
  name: "LiveKit Agents",
  category: "framework",
  description: "Real-time agent infrastructure",
  overview:
    "LiveKit offers real-time agent infrastructure and deployment flexibility. Kegryn focuses on integrating telephony with action-level authorization.",
  sections: [
    {
      title: "Architecture",
      body: "LiveKit Agents is an open-source framework for real-time audio, video and text agents. It supports SIP telephony, self-hosted servers and managed cloud deployment.",
    },
    {
      title: "Pricing and runtime economics",
      body: "LiveKit Cloud meters agent session time and other resources. Self-hosting shifts costs to compute, networking, operations and model providers; a framework license is not a complete deployment cost.",
    },
    {
      title: "Security and data ownership",
      body: "Compare room access controls, application tool authorization, recording policies and PII handling. Kegryn lists call-bound identity and scoped ephemeral tokens; room access and tool authorization solve different problems.",
    },
    {
      title: "Deployment trade-offs",
      body: "LiveKit suits code-first multimodal applications and teams seeking deployment control. Kegryn targets telephony runtime and identity requirements.",
    },
  ],
  sources: [
    "https://docs.livekit.io/agents/",
    "https://docs.livekit.io/deploy/admin/quotas-and-limits/",
    "https://kegryn.com/pricing",
  ],
} satisfies Comparison;
