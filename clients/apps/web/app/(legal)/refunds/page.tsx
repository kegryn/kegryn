import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Refund Policy",
  description: "Proposed refund and cancellation information for Kegryn billing.",
  robots: {
    index: false,
    follow: true,
  },
};

export default function RefundsPage() {
  return (
    <main>
      <article>
        <header>
          <h1>Refund Policy</h1>
          <p>Draft for review. Not an effective legal policy.</p>
        </header>
        <section>
          <h2>Billing scope</h2>
          <p>Kegryn&apos;s published pricing model describes subscriptions, included usage credits, prepaid wallet top-ups and metered usage.</p>
        </section>
        <section>
          <h2>Merchant of Record</h2>
          <p>Paddle is identified in the pricing model as Merchant of Record. Applicable buyer terms and refund procedures must be verified before publication.</p>
        </section>
        <section>
          <h2>Refund eligibility</h2>
          <p>Eligibility for subscription charges, unused prepaid balances and consumed usage must be confirmed. Nothing in the final policy should limit mandatory statutory rights.</p>
        </section>
        <section>
          <h2>Cancellations and requests</h2>
          <p>Cancellation timing, refund request channels, processing times and billing dispute procedures require approval.</p>
        </section>
      </article>
    </main>
  );
}
