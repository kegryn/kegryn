import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Acceptable Use Policy",
  description:
    "Understand Kegryn’s requirements for lawful voice automation, authorized tool execution, platform security and responsible use.",
  robots: {
    index: false,
    follow: true,
  },
};

export default function AcceptableUsePage() {
  return (
    <main>
      <article>
        <header>
          <h1>Acceptable Use Policy</h1>
          <p>
            Last updated: December 24, 2026 &middot; Effective: January 1, 2027
          </p>
        </header>

        <section>
          <h2>Lawful use</h2>
          <p>
            You must use Kegryn in accordance with applicable laws and obtain
            all permissions and consents required for calls, recordings,
            personal data processing, and automated actions.
          </p>
        </section>

        <section>
          <h2>Prohibited activities</h2>
          <p>
            You may not use Kegryn for fraud, deceptive impersonation, unlawful
            surveillance, harassment, unlawful unsolicited communications
            (including unauthorized robocalls or spam), or unauthorized access
            to systems or data.
          </p>
        </section>

        <section>
          <h2>Security and authorization</h2>
          <p>
            You must not circumvent authorization controls, ephemeral token
            boundaries, or rate limits; misuse credentials; disrupt
            infrastructure; or execute actions outside your granted permissions.
          </p>
        </section>

        <section>
          <h2>Customer responsibilities</h2>
          <p>
            You are responsible for configuring appropriate agent permissions
            and tool scopes, monitoring your agents, and ensuring that
            customer-selected carriers (BYOC), models (BYOM), and storage
            providers (BYOS) are used lawfully.
          </p>
        </section>

        <section>
          <h2>Enforcement and reporting</h2>
          <p>
            Kegryn may suspend or terminate access for violations of this policy
            or to protect platform integrity, subject to our{" "}
            <a href="/terms">Terms of Service</a>. Suspected abuse or security
            issues can be reported to{" "}
            <a href="mailto:abuse@kegryn.com">abuse@kegryn.com</a>.
          </p>
        </section>
      </article>
    </main>
  );
}
