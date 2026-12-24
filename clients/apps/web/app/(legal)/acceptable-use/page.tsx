import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Acceptable Use Policy",
  description: "Rules for responsible use of Kegryn voice infrastructure.",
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
          <p>Draft for review. Not an effective legal policy.</p>
        </header>
        <section>
          <h2>Lawful use</h2>
          <p>Customers must have the necessary authority to initiate calls, process personal data and execute actions through connected systems.</p>
        </section>
        <section>
          <h2>Prohibited conduct</h2>
          <p>Do not use the service for fraud, deceptive impersonation, unlawful recording, unsolicited calls that violate applicable law, harassment or unauthorized access.</p>
        </section>
        <section>
          <h2>Authorization and security</h2>
          <p>Do not bypass authorization controls, misuse credentials or interfere with service availability. Customers must configure permissions and oversight appropriate to their use case.</p>
        </section>
        <section>
          <h2>Enforcement</h2>
          <p>Proposed enforcement procedures, reporting contacts and suspension conditions require approval before publication.</p>
        </section>
      </article>
    </main>
  );
}
