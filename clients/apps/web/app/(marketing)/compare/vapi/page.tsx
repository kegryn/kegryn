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
      <p>Runtime economics and infrastructure ownership.</p>
      <p>Explore the differences between Kegryn and Vapi across runtime pricing, provider flexibility, data ownership and zero-trust authorization.</p>
    </main>
  );
}
