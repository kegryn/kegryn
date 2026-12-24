import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Refund Policy",
  description:
    "Review Kegryn’s non-refundable payment policy for subscriptions, prepaid wallet balances and metered runtime usage, including applicable exceptions.",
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
        </header>
        <section>
          <h2>General policy</h2>
          <p>Payments for Kegryn subscriptions, prepaid wallet top-ups and metered usage are non-refundable, except where required by applicable law or applicable Paddle terms.</p>
        </section>
        <section>
          <h2>Usage and credits</h2>
          <p>Consumed runtime usage and token minting charges are non-refundable, subject to the exceptions above. Included monthly usage credits do not roll over.</p>
        </section>
        <section>
          <h2>Cancellation</h2>
          <p>Cancellation does not automatically entitle you to a refund of amounts already paid. Applicable statutory cancellation rights remain unaffected.</p>
        </section>
        <section>
          <h2>Merchant of Record</h2>
          <p>Paddle acts as Merchant of Record for Kegryn payments. Refund requests and payment disputes are subject to applicable Paddle buyer terms and mandatory consumer protections.</p>
        </section>
      </article>
    </main>
  );
}
