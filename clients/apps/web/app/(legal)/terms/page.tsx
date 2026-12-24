import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Terms of Service",
  description: "Proposed contractual terms for access to Kegryn.",
  robots: {
    index: false,
    follow: true,
  },
};

export default function TermsPage() {
  return (
    <main>
      <article>
        <header>
          <h1>Terms of Service</h1>
          <p>Draft for review. Not an effective legal policy.</p>
        </header>
        <section>
          <h2>Agreement and eligibility</h2>
          <p>The contracting entity, customer eligibility, acceptance mechanism and effective date must be confirmed before these terms become operative.</p>
        </section>
        <section>
          <h2>Service and customer responsibilities</h2>
          <p>Kegryn provides voice runtime and authorization infrastructure. Customers are responsible for lawful use, configured permissions and their independently contracted providers.</p>
        </section>
        <section>
          <h2>Billing and subscriptions</h2>
          <p>The pricing model includes subscription fees, metered usage and prepaid credits. Final payment, renewal, cancellation and refund terms must align with Paddle and applicable law.</p>
        </section>
        <section>
          <h2>Intellectual property and confidentiality</h2>
          <p>Ownership, licenses, confidentiality and customer data rights require contractual approval.</p>
        </section>
        <section>
          <h2>Termination and liability</h2>
          <p>Suspension, termination, warranties, liability limits, dispute resolution and governing law require legal review.</p>
        </section>
      </article>
    </main>
  );
}
