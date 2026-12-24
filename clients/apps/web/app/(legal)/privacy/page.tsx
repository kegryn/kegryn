import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Privacy Policy",
  description: "Information about personal data processing in Kegryn.",
  robots: {
    index: false,
    follow: true,
  },
};

export default function PrivacyPage() {
  return (
    <main>
      <article>
        <header>
          <h1>Privacy Policy</h1>
          <p>Draft for review. Not an effective legal policy.</p>
        </header>
        <section>
          <h2>Scope</h2>
          <p>This policy is intended to explain processing associated with the website, customer accounts and voice runtime.</p>
        </section>
        <section>
          <h2>Information and purposes</h2>
          <p>Account details, billing information, call data and operational telemetry must be mapped to actual collection, purposes and applicable legal bases.</p>
        </section>
        <section>
          <h2>Provider infrastructure</h2>
          <p>Customer-selected carriers, models and storage providers may process data under separate arrangements. Kegryn&apos;s own processing responsibilities must be documented independently.</p>
        </section>
        <section>
          <h2>Retention and transfers</h2>
          <p>Retention periods, deletion procedures, processing locations and transfer safeguards are pending verification.</p>
        </section>
        <section>
          <h2>Rights and contact</h2>
          <p>Applicable privacy rights, request procedures, controller identity and privacy contact details must be confirmed.</p>
        </section>
      </article>
    </main>
  );
}
