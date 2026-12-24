import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Kegryn vs. LiveKit Agents: Runtime Security",
  description:
    "Compare Kegryn and LiveKit Agents across call-bound authorization, infrastructure ownership and production voice agent deployment.",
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
        <h2>Real-time agent infrastructure</h2>
        <p>
          LiveKit offers real-time agent infrastructure and deployment
          flexibility. Kegryn focuses on integrating telephony with action-level
          authorization.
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
          LiveKit Agents is an open-source framework for real-time audio, video
          and text agents. It supports SIP telephony, self-hosted servers and
          managed cloud deployment.
        </p>
      </section>
      <section>
        <h2>Pricing and runtime economics</h2>
        <p>
          LiveKit Cloud meters agent session time and other resources.
          Self-hosting shifts costs to compute, networking, operations and model
          providers; a framework license is not a complete deployment cost.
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
          Compare room access controls, application tool authorization,
          recording policies and PII handling. Kegryn lists call-bound identity
          and scoped ephemeral tokens; room access and tool authorization solve
          different problems.
        </p>
      </section>
      <section>
        <h2>Deployment trade-offs</h2>
        <p>
          LiveKit suits code-first multimodal applications and teams seeking
          deployment control. Kegryn targets telephony runtime and identity
          requirements.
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
            <a href="https://docs.livekit.io/agents/">
              https://docs.livekit.io/agents/
            </a>
          </li>
          <li>
            <a href="https://docs.livekit.io/deploy/admin/quotas-and-limits/">
              https://docs.livekit.io/deploy/admin/quotas-and-limits/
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
