import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Kegryn vs. Bland AI: Unbundled Runtime",
  description: "Compare Kegryn and Bland AI across runtime pricing, carrier and model flexibility, voice activity detection, and authorization.",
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
      <p>Unbundled voice infrastructure.</p>
      <p>Explore the differences in runtime architecture, pricing models, provider flexibility and infrastructure control.</p>
    </main>
  );
}
