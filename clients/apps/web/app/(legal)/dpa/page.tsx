import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Data Processing Addendum",
  description: "Proposed data processing terms for Kegryn customers.",
  robots: {
    index: false,
    follow: true,
  },
};

export default function DpaPage() {
  return (
    <main>
      <article>
        <header>
          <h1>Data Processing Addendum</h1>
          <p>Draft for review. Not an effective legal policy.</p>
        </header>
        <section>
          <h2>Scope and roles</h2>
          <p>Where Kegryn processes personal data on behalf of a customer, the parties must establish their respective controller and processor obligations.</p>
        </section>
        <section>
          <h2>Processing instructions</h2>
          <p>The final agreement must define the subject matter, duration, nature, purposes, data categories and documented processing instructions.</p>
        </section>
        <section>
          <h2>Security and assistance</h2>
          <p>Confidentiality, security measures, incident notification, individual rights assistance and audit arrangements require contractual confirmation.</p>
        </section>
        <section>
          <h2>Subprocessors and transfers</h2>
          <p>The final agreement must specify subprocessor authorization, transfer safeguards and applicable contractual mechanisms.</p>
        </section>
        <section>
          <h2>Return and deletion</h2>
          <p>Return, deletion and retention obligations must reflect verified operational capabilities.</p>
        </section>
      </article>
    </main>
  );
}
