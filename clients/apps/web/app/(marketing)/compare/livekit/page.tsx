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
      <p>Real-time infrastructure and runtime security.</p>
      <p>Compare two approaches to deploying voice agents, with a focus on telephony, identity, authorization and production security.</p>
    </main>
  );
}
