import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Privacy Policy",
  description:
    "Learn how Kegryn handles personal information across its website, customer accounts and voice runtime, including data rights and third-party processing.",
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
          <p>
            Last updated: December 24, 2026 &middot; Effective: January 1, 2027
          </p>
        </header>

        <section>
          <h2>Scope</h2>
          <p>
            This policy covers personal information associated with Kegryn
            websites, accounts, and voice runtime services.
          </p>
        </section>

        <section>
          <h2>Information and purposes</h2>
          <p>
            Depending on your use of the service, information may include
            account details, billing information, call metadata, and operational
            telemetry. Such information supports service delivery, account
            administration, security, and billing.
          </p>
        </section>

        <section>
          <h2>Customer-controlled infrastructure</h2>
          <p>
            Customer-selected carriers (BYOC), models (BYOM), and storage
            providers (BYOS) may process information under their own agreements.
            Customers are responsible for their selection and configuration of
            those providers.
          </p>
        </section>

        <section>
          <h2>Sharing and retention</h2>
          <p>
            Personal information may be processed by the third-party service
            providers listed in our Subprocessor List (including Paddle as
            Merchant of Record for billing and payments). Retention and
            international transfers are subject to applicable legal and
            contractual requirements.
          </p>
        </section>

        <section>
          <h2>Your rights</h2>
          <p>
            Depending on applicable law, you may have rights to access, correct,
            delete, or restrict processing of personal information, object to
            processing, or request portability. Requests can be submitted to{" "}
            <a href="mailto:privacy@kegryn.com">privacy@kegryn.com</a>.
          </p>
        </section>
      </article>
    </main>
  );
}
