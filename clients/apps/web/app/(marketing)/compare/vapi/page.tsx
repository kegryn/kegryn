import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Kegryn vs. Vapi: Pricing & Security",
  description:
    "Compare Kegryn and Vapi across call-bound authorization, infrastructure ownership and production voice agent deployment.",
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
        <h2>Flexible voice orchestration</h2>
        <p>
          Vapi focuses on composing voice agents and provider integrations.
          Kegryn focuses on the authorization boundary between an agent and
          sensitive business systems.
        </p>
      </section>
      <section>
        <h2>Zero standing agent credentials</h2>
        <p>
          Kegryn is designed to verify live call state, evaluate authorization
          policy and issue short-lived, task-scoped credentials for permitted
          tool invocations. The model proposes an action; authorization is a
          separate decision.
        </p>
      </section>
      <section>
        <h2>Infrastructure sovereignty</h2>
        <p>
          Bring your own SIP carrier, models and S3-compatible audio storage (on
          paid plans). Provider ownership does not by itself guarantee data
          residency or regulatory compliance.
        </p>
      </section>
      <section>
        <h2>Production privacy and telephony</h2>
        <p>
          Kegryn lists native 8 kHz VAD and always-on PII redaction across
          plans. These features do not establish a latency advantage or
          compliance certification.
        </p>
      </section>
      <section>
        <h2>Architecture</h2>
        <p>
          Vapi provides managed voice orchestration with interchangeable speech
          and language models, including customer-supplied provider credentials.
        </p>
      </section>
      <section>
        <h2>Pricing and runtime economics</h2>
        <p>
          Usage-only hosting is $0.05/min, excluding model and transport costs.
          Optional support packages and additional concurrency affect the bill.
        </p>
      </section>
      <section>
        <h2>Kegryn cost model</h2>
        <p>
          Kegryn Core is listed at $99/month with $70 in non-rolling usage
          credit, $0.03 per runtime minute and $0.001 per minted token. At
          10,000 minutes and 10,000 tokens, metered usage is $310 and the
          platform bill is $339 after credit, excluding taxes, concurrency
          add-ons and external carrier, model and storage costs. This is
          illustrative, not an equivalent all-in competitor quote.
        </p>
      </section>
      <section>
        <h2>Security and data ownership</h2>
        <p>
          Vapi offers zero data retention with paid success packages. Compare
          retention settings and tool credential scope rather than assuming that
          either platform lacks security controls.
        </p>
      </section>
      <section>
        <h2>Deployment trade-offs</h2>
        <p>
          Vapi is attractive for managed orchestration and model integrations;
          Kegryn targets teams that want separately owned infrastructure and
          call-bound tool identity.
        </p>
      </section>
      <section>
        <h2>Sources</h2>
        <p>
          Competitor references are provided for verification. Kegryn figures
          are from its supplied pricing model; implementation has not been
          independently audited.
        </p>
        <ul>
          <li>
            <a href="https://vapi.ai/pricing">https://vapi.ai/pricing</a>
          </li>
          <li>
            <a href="https://docs.vapi.ai/faq">https://docs.vapi.ai/faq</a>
          </li>
          <li>
            <a href="https://kegryn.com/pricing.md">
              https://kegryn.com/pricing.md
            </a>
          </li>
        </ul>
      </section>
    </main>
  );
}
