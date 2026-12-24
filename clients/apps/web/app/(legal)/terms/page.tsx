import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Terms of Service",
  description:
    "Review the terms governing Kegryn accounts, voice runtime services, customer responsibilities, usage-based billing and third-party infrastructure.",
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
          <p>
            Last updated: December 24, 2026 &middot; Effective: January 1, 2027
          </p>
        </header>

        <section>
          <h2>Scope</h2>
          <p>
            These terms govern use of Kegryn voice runtime and zero-trust
            authorization services.
          </p>
        </section>

        <section>
          <h2>Accounts and responsibilities</h2>
          <p>
            You are responsible for maintaining account security, configuring
            agent permissions and tool scopes, and ensuring lawful use of the
            service and connected systems.
          </p>
        </section>

        <section>
          <h2>Third-party infrastructure</h2>
          <p>
            Customer-selected carriers (BYOC), models (BYOM), and storage
            services (BYOS) are subject to their respective provider agreements
            and charges.
          </p>
        </section>

        <section>
          <h2>Billing</h2>
          <p>
            Kegryn charges subscription fees, prepaid wallet top-ups, and
            metered usage (runtime minutes and token authorizations) according to
            the applicable plan. Included monthly usage credits do not roll over.
            Payments are processed via Paddle as Merchant of Record and are
            non-refundable except where required by law or applicable Paddle
            terms.
          </p>
        </section>

        <section>
          <h2>Acceptable use</h2>
          <p>
            Use of the service is subject to the Acceptable Use Policy. Customers
            must not circumvent security controls, token boundaries, or rate
            limits, nor use the service for unlawful activities.
          </p>
        </section>

        <section>
          <h2>Data protection</h2>
          <p>
            Personal data processing is subject to applicable law, the Privacy
            Policy, the Subprocessor List, and any executed Data Processing
            Addendum.
          </p>
        </section>
      </article>
    </main>
  );
}
