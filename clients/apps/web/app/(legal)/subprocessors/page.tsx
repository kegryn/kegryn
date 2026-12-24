import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Subprocessor List",
  description: "Information about third parties processing customer personal data for Kegryn.",
  robots: {
    index: false,
    follow: true,
  },
};

export default function SubprocessorsPage() {
  return (
    <main>
      <article>
        <header>
          <h1>Subprocessor List</h1>
          <p>Draft for review. Not an effective legal policy.</p>
        </header>
        <section>
          <h2>Scope</h2>
          <p>This list is intended to identify third parties engaged by Kegryn to process customer personal data on its behalf.</p>
        </section>
        <section>
          <h2>Provider inventory</h2>
          <p>Provider legal names, services, processing locations and data categories are pending verification. No provider is represented as an approved subprocessor in this draft.</p>
        </section>
        <section>
          <h2>Customer-selected providers</h2>
          <p>Carriers, models and storage providers contracted directly by customers are not automatically Kegryn subprocessors. Classification depends on the actual processing arrangement.</p>
        </section>
        <section>
          <h2>Changes</h2>
          <p>Notification procedures and objection rights must be aligned with the final Data Processing Addendum.</p>
        </section>
      </article>
    </main>
  );
}
