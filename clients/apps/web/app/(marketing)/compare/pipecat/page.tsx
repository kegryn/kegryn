import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Kegryn vs. Pipecat: Telephony & Identity",
  description: "Compare Kegryn and Pipecat across voice runtime flexibility, telephony infrastructure, SIP security, PII redaction, and identity management.",
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/compare/pipecat.md",
    },
  },
};

export default function Page() {
  return (
    <main>
      <h1>Kegryn vs. Pipecat</h1>
      <section>
        <h2>Architecture</h2>
        <p>Pipecat is an open-source Python framework for composing AI services, network transports and audio processing. It supports phone agents and self-hosted or cloud deployment.</p>
      </section>
      <section>
        <h2>Pricing and runtime economics</h2>
        <p>The BSD-2 licensed framework is free to use. Budget separately for hosting, transport, model providers, storage and operational engineering.</p>
      </section>
      <section>
        <h2>Kegryn cost model</h2>
        <p>Kegryn Core is listed at $99/month with $70 in non-rolling usage credit, $0.03 per runtime minute and $0.001 per minted token. At 10,000 minutes and 10,000 tokens, metered usage is $310 and the platform bill is $339 after credit, excluding taxes, concurrency add-ons and external carrier, model and storage costs. This is illustrative, not an equivalent all-in competitor quote.</p>
      </section>
      <section>
        <h2>Security and data ownership</h2>
        <p>Application teams should evaluate tool authorization, data retention and redaction in their chosen stack. Kegryn lists call-bound identity, ephemeral token minting and PII redaction as runtime features.</p>
      </section>
      <section>
        <h2>Deployment trade-offs</h2>
        <p>Pipecat suits teams wanting custom pipeline logic and transport flexibility. Kegryn targets teams seeking a packaged telephony runtime and identity layer.</p>
      </section>
      <section>
        <h2>Sources</h2>
        <p>Competitor documentation reviewed December 24, 2026. Kegryn figures are from its supplied pricing model; implementation has not been independently audited.</p>
        <ul>
          <li><a href="https://docs.pipecat.ai/pipecat/get-started/introduction">https://docs.pipecat.ai/pipecat/get-started/introduction</a></li>
          <li><a href="https://kegryn.com/pricing.md">https://kegryn.com/pricing.md</a></li>
        </ul>
      </section>
    </main>
  );
}
