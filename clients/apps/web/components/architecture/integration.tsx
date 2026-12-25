import Image from "next/image";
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
          {[{ name: "AssemblyAI", slug: "assemblyai" }, { name: "Cartesia", slug: "cartesia" }, { name: "Deepgram", slug: "deepgram" }, { name: "ElevenLabs", slug: "elevenlabs" }, { name: "Google Gemini", slug: "gemini" }, { name: "OpenAI", slug: "openai" }].map(({ name, slug }) => (
            <li key={slug} className="flex flex-col items-center gap-3 rounded-lg border bg-card p-4 text-center font-medium">
              <div className="flex size-12 items-center justify-center rounded-md bg-white p-2">
                <Image src={`/providers/${slug}.svg`} alt="" width={32} height={32} unoptimized className="size-8 object-contain" />
              </div>
              <span>{name}</span>
            </li>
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
