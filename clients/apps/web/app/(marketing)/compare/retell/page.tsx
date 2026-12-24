import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Kegryn vs. Retell AI: BYOC & Privacy",
  description:
    "Compare Kegryn and Retell AI across call-bound authorization, infrastructure ownership and production voice agent deployment.",
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/compare/retell.md",
    },
  },
};

export default function Page() {
  return (
    <main>
      <h1>Kegryn vs. Retell AI</h1>
      <section>
        <h2>Managed voice agent deployment</h2>
        <p>
          Retell focuses on managed agent deployment. Kegryn focuses on teams
          that need control over infrastructure and authorization of real-world
          actions.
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
          Retell provides managed voice agents with custom telephony support and
          configurable model and voice choices.
        </p>
      </section>
      <section>
        <h2>Pricing and runtime economics</h2>
        <p>
          Retell lists voice infrastructure at $0.055/min, with model, voice and
          optional feature charges. Its published PII removal add-on is
          $0.01/min; custom telephony carrier costs remain separate.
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
          Kegryn lists always-on PII redaction and customer-owned storage on
          paid plans. Evaluate redaction coverage, retention and tool
          authorization independently; redaction is not equivalent to zero
          retention.
        </p>
      </section>
      <section>
        <h2>Deployment trade-offs</h2>
        <p>
          Retell suits teams seeking managed agent deployment; Kegryn targets
          teams prioritizing provider ownership and runtime identity.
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
            <a href="https://www.retellai.com/pricing">
              https://www.retellai.com/pricing
            </a>
          </li>
          <li>
            <a href="https://www.retellai.com/pricing-calculator">
              https://www.retellai.com/pricing-calculator
            </a>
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
