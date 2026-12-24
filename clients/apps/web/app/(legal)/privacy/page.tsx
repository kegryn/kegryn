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
        </header>
        <section>
          <h2>Scope</h2>
          <p>This policy covers personal information associated with Kegryn websites, accounts and voice runtime services.</p>
        </section>
        <section>
          <h2>Information and purposes</h2>
          <p>Depending on your use of the service, information may include account details, billing information, call data and operational telemetry. Such information supports service delivery, account administration, security and billing.</p>
        </section>
        <section>
          <h2>Customer-controlled infrastructure</h2>
          <p>Customer-selected carriers, models and storage providers may process information under their own agreements. Customers are responsible for their selection and configuration of those providers.</p>
        </section>
        <section>
          <h2>Sharing and retention</h2>
          <p>Personal information may be processed by service providers supporting Kegryn. Retention and international transfers are subject to applicable legal and contractual requirements.</p>
        </section>
        <section>
          <h2>Your rights</h2>
          <p>Depending on applicable law, you may have rights to access, correct, delete or restrict processing of personal information, object to processing or request portability.</p>
        </section>
      </article>
    </main>
  );
}
