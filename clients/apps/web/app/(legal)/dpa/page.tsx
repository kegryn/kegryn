import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Data Processing Addendum",
  description:
    "Review Kegryn’s data processing terms covering customer personal data, security, subprocessors and data protection responsibilities.",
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
        </header>
        <section>
          <h2>Scope and roles</h2>
          <p>To the extent Kegryn processes personal data on behalf of a customer, the customer acts as controller or processor and Kegryn acts as processor or subprocessor, as applicable.</p>
        </section>
        <section>
          <h2>Processing instructions</h2>
          <p>Processing is limited to providing the contracted service and lawful documented customer instructions, subject to applicable legal requirements.</p>
        </section>
        <section>
          <h2>Data protection</h2>
          <p>The parties must comply with applicable data protection obligations, including requirements concerning confidentiality, security, individual rights and personal data breaches.</p>
        </section>
        <section>
          <h2>Subprocessors and transfers</h2>
          <p>Subprocessor arrangements and international transfers are subject to applicable data protection law and the safeguards agreed between the parties.</p>
        </section>
        <section>
          <h2>Return and deletion</h2>
          <p>Return or deletion of customer personal data is subject to applicable law and the parties&apos; agreed contractual and retention requirements.</p>
        </section>
      </article>
    </main>
  );
}
