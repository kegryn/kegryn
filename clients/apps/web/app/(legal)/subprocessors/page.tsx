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

const SUBPROCESSORS = [
  {
    name: "Hetzner",
    entity: "Hetzner Online GmbH",
    role: "Infrastructure & hosting",
  },
  {
    name: "Cloudflare",
    entity: "Cloudflare, Inc.",
    role: "DNS & edge proxy",
  },
  {
    name: "Vercel",
    entity: "Vercel Inc.",
    role: "Web hosting",
  },
  {
    name: "Reloop",
    entity: "Reloop Labs",
    role: "Transactional email",
  },
  {
    name: "Paddle",
    entity: "Paddle.com Market Limited / Paddle.com Inc.",
    role: "Billing & payments",
  },
] as const;

export default function SubprocessorsPage() {
  return (
    <main>
      <article>
        <header>
          <h1>Subprocessor List</h1>
          <p>
            Last updated: December 24, 2026 &middot; Effective: January 1, 2027
          </p>
        </header>

        <section>
          <h2>Provider list</h2>
          <p>
            Kegryn identifies Hetzner, Cloudflare, Paddle, Reloop, and Vercel as
            service providers. Their data protection roles depend on the
            relevant processing activity and contractual arrangements.
          </p>
          <div className="min-w-0 overflow-x-auto rounded-lg border">
            <table>
              <thead>
                <tr>
                  <th scope="col">Subprocessor</th>
                  <th scope="col">Legal entity</th>
                  <th scope="col">Role</th>
                </tr>
              </thead>
              <tbody>
                {SUBPROCESSORS.map((provider) => (
                  <tr key={provider.name}>
                    <td>{provider.name}</td>
                    <td>{provider.entity}</td>
                    <td>{provider.role}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        <section>
          <h2>Customer-selected providers</h2>
          <p>
            Carriers, models, and storage providers contracted directly by
            customers under BYOC, BYOM, and BYOS are not Kegryn subprocessors.
            Real-time telephony and WebRTC media endpoints (such as{" "}
            <code>sip.kegryn.com</code> and <code>turn.kegryn.com</code>) use
            DNS-only resolution and terminate directly on Kegryn&apos;s EU
            infrastructure rather than being proxied through Cloudflare or
            Vercel.
          </p>
        </section>

        <section>
          <h2>Data protection</h2>
          <p>
            Third-party processing is subject to applicable data protection
            requirements, transfer mechanisms, and relevant contractual
            arrangements. Notices of subprocessor changes are published prior to
            onboarding new providers.
          </p>
        </section>
      </article>
    </main>
  );
}
