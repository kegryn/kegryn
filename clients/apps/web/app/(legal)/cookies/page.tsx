import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Cookie Policy",
  description:
    "Learn about cookies and similar technologies, their purposes, and your choices when using Kegryn websites and applications.",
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
          <p>
            Last updated: December 24, 2026 &middot; Effective: January 1, 2027
          </p>
        </header>

        <section>
          <h2>About cookies</h2>
          <p>
            Cookies are small files stored on your device. Similar technologies
            include local storage and session storage.
          </p>
        </section>

        <section>
          <h2>Purposes</h2>
          <p>
            Cookies and similar technologies support authentication, security
            (including edge protection via Cloudflare), session continuity, and
            user preferences. Optional analytics or tracking technologies, where
            used, are subject to applicable consent requirements.
          </p>
        </section>

        <section>
          <h2>Your choices</h2>
          <p>
            You can manage cookies through your browser settings and any consent
            controls made available by Kegryn. Disabling essential technologies
            may affect service functionality. For broader information on how
            personal data is handled, see our{" "}
            <a href="/privacy">Privacy Policy</a>.
          </p>
        </section>
      </article>
    </main>
  );
}
