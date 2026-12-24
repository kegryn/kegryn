import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Subprocessor List",
  description:
    "View the third-party providers supporting Kegryn’s infrastructure, platform operations and payment processing.",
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
        </header>
        <section>
          <h2>Provider list</h2>
          <p>Kegryn identifies Hetzner, Cloudflare, Paddle, Reloop and Vercel as service providers. Their data protection roles depend on the relevant processing activity and contractual arrangements.</p>
          <ul>
            <li>Hetzner</li>
            <li>Cloudflare</li>
            <li>Paddle</li>
            <li>Reloop</li>
            <li>Vercel</li>
          </ul>
        </section>
        <section>
          <h2>Customer-selected providers</h2>
          <p>Carriers, models and storage providers contracted directly by customers are not automatically Kegryn subprocessors.</p>
        </section>
        <section>
          <h2>Data protection</h2>
          <p>Third-party processing is subject to applicable data protection requirements and relevant contractual arrangements.</p>
        </section>
      </article>
    </main>
  );
}
