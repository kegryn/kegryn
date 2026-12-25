import { Button } from "@kegryn/ui/components/button";
import Link from "next/link";
import { ApplicationIntegration } from "@/components/graphics/application-integration";
import { Section } from "@/components/layout/section";

export function Integration() {
  return (
    <Section title="Bring your own providers" className="border-t">
      <figure className="rounded-lg border bg-card p-5 md:p-8">
        <div className="mx-auto max-w-lg"><ApplicationIntegration /></div>
      </figure>
      <div className="flex flex-col gap-3">
        <h3 className="text-heading font-medium">Model provider integrations</h3>
        <ul className="grid grid-cols-2 gap-3 md:grid-cols-3">
          {["AssemblyAI", "Cartesia", "Deepgram", "ElevenLabs", "Google Gemini", "OpenAI"].map((provider) => (
            <li key={provider} className="rounded-lg border bg-card p-4 text-center font-medium">{provider}</li>
          ))}
        </ul>
        <p className="text-xs text-muted-foreground">Provider adapters available in the runtime. Capabilities vary by provider.</p>
      </div>
      <dl className="grid gap-stack md:grid-cols-3">
        {[
          ["BYOC", "SIP carrier"],
          ["BYOM", "AI models"],
          ["BYOS", "Audio storage on paid plans"],
        ].map(([term, description]) => (
          <div key={term} className="flex flex-col gap-2 border-t pt-4">
            <dt className="font-mono text-title">{term}</dt>
            <dd className="text-muted-foreground">{description}</dd>
          </div>
        ))}
      </dl>
      <div className="flex flex-wrap gap-3">
        <Button render={<Link href="/pricing" />} nativeButton={false}>View pricing</Button>
        <Button variant="outline" render={<a href="mailto:contact@kegryn.com" />} nativeButton={false}>Contact sales</Button>
      </div>
    </Section>
  );
}
