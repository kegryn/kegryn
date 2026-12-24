import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Compare Voice Agent Runtimes",
  description: "Compare Kegryn with Vapi, Retell AI, Bland AI, LiveKit Agents, and Pipecat across pricing, infrastructure ownership, privacy, and security.",
};

export default function Page() {
  return (
    <main>
      <h1>Compare voice agent runtimes</h1>
      <p>
        Choosing a voice agent runtime means making decisions about infrastructure
        ownership, runtime economics, provider flexibility, security and data privacy.
      </p>
      <p>
        Explore how Kegryn compares with managed voice AI platforms and open-source
        frameworks.
      </p>
      <h2>Managed voice AI platforms</h2>
      <ul>
        <li><Link href="/compare/vapi">Kegryn vs. Vapi</Link></li>
        <li><Link href="/compare/retell">Kegryn vs. Retell AI</Link></li>
        <li><Link href="/compare/bland">Kegryn vs. Bland AI</Link></li>
      </ul>
      <h2>Infrastructure and frameworks</h2>
      <ul>
        <li><Link href="/compare/livekit">Kegryn vs. LiveKit Agents</Link></li>
        <li><Link href="/compare/pipecat">Kegryn vs. Pipecat</Link></li>
      </ul>
    </main>
  );
}
