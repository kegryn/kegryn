import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Kegryn vs. Retell AI: BYOC & Privacy",
  description: "Compare Kegryn and Retell AI across carrier, model, and storage ownership, PII redaction, and tool authorization.",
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
      <p>Infrastructure ownership and data privacy.</p>
      <p>Compare Kegryn and Retell AI across carrier, model and storage ownership, privacy controls and runtime security.</p>
    </main>
  );
}
