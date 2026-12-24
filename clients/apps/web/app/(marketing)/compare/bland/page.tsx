import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Kegryn vs. Bland AI: Unbundled Runtime",
  description:
    "Compare Kegryn and Bland AI across call-bound authorization, infrastructure ownership and production voice agent deployment.",
  alternates: {
    types: {
      "text/markdown": "https://kegryn.com/compare/bland.md",
    },
  },
};

export default function Page() {
  return (
    <main>
      <h1>Kegryn vs. Bland AI</h1>
      <section>
        <h2>Managed voice automation</h2>
        <p>
          Bland offers managed voice automation. Kegryn focuses on separately
          owned provider infrastructure and task-scoped authorization.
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
          Bland offers a managed voice platform with its own model stack and
          support for customer telephony.
        </p>
      </section>
      <section>
        <h2>Pricing and runtime economics</h2>
        <p>
          Start costs $0.14/min with no monthly platform fee; Build costs
          $0.12/min plus $299/month. These rates include speech recognition,
          language model and speech synthesis; telephony is separate.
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
          Bland offers enterprise isolation and security controls. Kegryn lists
          call-bound identity and PII redaction; compare actual data flows and
          authorization requirements.
        </p>
      </section>
      <section>
        <h2>Deployment trade-offs</h2>
        <p>
          Bland bundles model operations, reducing integration work. Kegryn
          separates model selection and billing, giving teams more
          responsibility for provider integration.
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
            <a href="https://www.bland.ai/pricing">
              https://www.bland.ai/pricing
            </a>
          </li>
          <li>
            <a href="https://www.bland.ai/ai-information">
              https://www.bland.ai/ai-information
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
