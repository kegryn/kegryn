import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Kegryn vs. Vapi: Pricing & Security",
  description: "Compare Kegryn and Vapi across runtime pricing, hosting, audio storage, PII redaction, and call-bound authorization.",
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/compare/vapi.md",
    },
  },
};

export default function Page() {
  return (
    <main>
      <h1>Kegryn vs. Vapi</h1>
      <section>
        <h2>Architecture</h2>
        <p>Vapi provides managed voice orchestration with interchangeable speech and language models, including customer-supplied provider credentials.</p>
      </section>
      <section>
        <h2>Pricing and runtime economics</h2>
        <p>Usage-only hosting is $0.05/min, excluding model and transport costs. Optional support packages and additional concurrency affect the bill.</p>
      </section>
      <section>
        <h2>Kegryn cost model</h2>
        <p>Kegryn Core is listed at $99/month with $70 in non-rolling usage credit, $0.03 per runtime minute and $0.001 per minted token. At 10,000 minutes and 10,000 tokens, metered usage is $310 and the platform bill is $339 after credit, excluding taxes, concurrency add-ons and external carrier, model and storage costs. This is illustrative, not an equivalent all-in competitor quote.</p>
      </section>
      <section>
        <h2>Security and data ownership</h2>
        <p>Vapi offers zero data retention with paid success packages. Compare retention settings and tool credential scope rather than assuming that either platform lacks security controls.</p>
      </section>
      <section>
        <h2>Deployment trade-offs</h2>
        <p>Vapi is attractive for managed orchestration and model integrations; Kegryn targets teams that want separately owned infrastructure and call-bound tool identity.</p>
      </section>
      <section>
        <h2>Sources</h2>
        <p>Competitor documentation reviewed December 24, 2026. Kegryn figures are from its supplied pricing model; implementation has not been independently audited.</p>
        <ul>
          <li><a href="https://vapi.ai/pricing">https://vapi.ai/pricing</a></li>
          <li><a href="https://docs.vapi.ai/faq">https://docs.vapi.ai/faq</a></li>
          <li><a href="https://kegryn.com/pricing.md">https://kegryn.com/pricing.md</a></li>
        </ul>
      </section>
    </main>
  );
}
