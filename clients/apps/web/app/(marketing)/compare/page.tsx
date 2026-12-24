import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Compare Voice Agent Runtimes",
  description:
    "Compare zero-trust authorization, infrastructure sovereignty and production telephony across Kegryn and other voice agent platforms.",
};

export default function Page() {
  return (
    <main>
      <h1>Compare runtimes for action-taking voice agents</h1>
      <p>
        Building a voice agent is different from authorizing it to take real
        actions. Kegryn is designed for engineering and security teams
        connecting voice agents to sensitive APIs and business systems.
      </p>
      <h2>Zero-trust authorization</h2>
      <p>
        Verify live call state and authorize each permitted tool invocation with
        short-lived, task-scoped credentials instead of standing agent-facing
        keys.
      </p>
      <h2>Infrastructure sovereignty</h2>
      <p>
        Bring your own SIP carrier, models and, on paid plans, S3-compatible
        audio storage.
      </p>
      <h2>Production telephony and privacy</h2>
      <p>
        Kegryn lists native 8 kHz voice activity detection, always-on PII
        redaction and auditable runtime operations.
      </p>
      <h2>Managed voice AI platforms</h2>
      <ul>
        <li>
          <Link href="/compare/vapi">Kegryn vs. Vapi</Link>
        </li>
        <li>
          <Link href="/compare/retell">Kegryn vs. Retell AI</Link>
        </li>
        <li>
          <Link href="/compare/bland">Kegryn vs. Bland AI</Link>
        </li>
      </ul>
      <h2>Infrastructure and frameworks</h2>
      <ul>
        <li>
          <Link href="/compare/livekit">Kegryn vs. LiveKit Agents</Link>
        </li>
        <li>
          <Link href="/compare/pipecat">Kegryn vs. Pipecat</Link>
        </li>
      </ul>
    </main>
  );
}
