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
        </header>
        <section>
          <h2>Lawful use</h2>
          <p>You must use Kegryn in accordance with applicable laws and obtain all permissions and consents required for calls, recordings, personal data processing and automated actions.</p>
        </section>
        <section>
          <h2>Prohibited activities</h2>
          <p>You may not use Kegryn for fraud, deceptive impersonation, unlawful surveillance, harassment, unlawful unsolicited communications or unauthorized access to systems or data.</p>
        </section>
        <section>
          <h2>Security and authorization</h2>
          <p>You must not circumvent authorization controls, misuse credentials, disrupt infrastructure or execute actions outside your granted permissions.</p>
        </section>
        <section>
          <h2>Customer responsibilities</h2>
          <p>You are responsible for configuring appropriate permissions, monitoring your agents and ensuring that connected services are used lawfully.</p>
        </section>
      </article>
    </main>
  );
}
