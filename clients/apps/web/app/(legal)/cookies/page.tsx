import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Cookie Policy",
  description: "Information about cookies and similar technologies used by Kegryn.",
  robots: {
    index: false,
    follow: true,
  },
};

export default function CookiesPage() {
  return (
    <main>
      <article>
        <header>
          <h1>Cookie Policy</h1>
          <p>Draft for review. Not an effective legal policy.</p>
        </header>
        <section>
          <h2>Scope</h2>
          <p>This policy is intended to cover cookies, local storage and similar technologies used by Kegryn websites and applications.</p>
        </section>
        <section>
          <h2>Cookie categories</h2>
          <p>Essential authentication and security technologies, preferences and optional analytics must be documented against the actual implementation.</p>
        </section>
        <section>
          <h2>Choices and consent</h2>
          <p>Applicable consent mechanisms, browser controls and withdrawal options must be confirmed before publication.</p>
        </section>
        <section>
          <h2>Cookie inventory</h2>
          <p>Cookie names, providers, purposes and lifetimes are pending technical verification.</p>
        </section>
      </article>
    </main>
  );
}
