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
      <p>Voice agent orchestration and production infrastructure.</p>
      <p>Explore the differences between a voice AI framework and Kegryn&apos;s approach to telephony, runtime infrastructure and zero-trust identity.</p>
    </main>
  );
}
