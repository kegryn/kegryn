import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Kegryn vs. LiveKit Agents: Runtime Security",
  description: "Compare Kegryn and LiveKit Agents across real-time voice infrastructure, call-bound identity, tool authorization, SIP security, and PII redaction.",
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/compare/livekit.md",
    },
  },
};

export default function Page() {
  return (
    <main>
      <h1>Kegryn vs. LiveKit Agents</h1>
      <section>
        <h2>Architecture</h2>
        <p>LiveKit Agents is an open-source framework for real-time audio, video and text agents. It supports SIP telephony, self-hosted servers and managed cloud deployment.</p>
      </section>
      <section>
        <h2>Pricing and runtime economics</h2>
        <p>LiveKit Cloud meters agent session time and other resources. Self-hosting shifts costs to compute, networking, operations and model providers; a framework license is not a complete deployment cost.</p>
      </section>
      <section>
        <h2>Kegryn cost model</h2>
        <p>Kegryn Core is listed at $99/month with $70 in non-rolling usage credit, $0.03 per runtime minute and $0.001 per minted token. At 10,000 minutes and 10,000 tokens, metered usage is $310 and the platform bill is $339 after credit, excluding taxes, concurrency add-ons and external carrier, model and storage costs. This is illustrative, not an equivalent all-in competitor quote.</p>
      </section>
      <section>
        <h2>Security and data ownership</h2>
        <p>Compare room access controls, application tool authorization, recording policies and PII handling. Kegryn lists call-bound identity and scoped ephemeral tokens; room access and tool authorization solve different problems.</p>
      </section>
      <section>
        <h2>Deployment trade-offs</h2>
        <p>LiveKit suits code-first multimodal applications and teams seeking deployment control. Kegryn targets telephony runtime and identity requirements.</p>
      </section>
      <section>
        <h2>Sources</h2>
        <p>Competitor documentation reviewed December 24, 2026. Kegryn figures are from its supplied pricing model; implementation has not been independently audited.</p>
        <ul>
          <li><a href="https://docs.livekit.io/agents/">https://docs.livekit.io/agents/</a></li>
          <li><a href="https://docs.livekit.io/deploy/admin/quotas-and-limits/">https://docs.livekit.io/deploy/admin/quotas-and-limits/</a></li>
          <li><a href="https://kegryn.com/pricing.md">https://kegryn.com/pricing.md</a></li>
        </ul>
      </section>
    </main>
  );
}
