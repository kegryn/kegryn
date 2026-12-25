import Image from "next/image";

const providers = [
  { name: "AssemblyAI", slug: "assemblyai" },
  { name: "Cartesia", slug: "cartesia" },
  { name: "Deepgram", slug: "deepgram" },
  { name: "ElevenLabs", slug: "elevenlabs" },
  { name: "Google Gemini", slug: "gemini" },
  { name: "OpenAI", slug: "openai" },
] as const;

export function ProviderLogos() {
  return (
    <ul className="grid grid-cols-2 gap-6 sm:grid-cols-3 lg:grid-cols-6">
      {providers.map(({ name, slug }) => (
        <li key={slug} className="flex items-center justify-center gap-2">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-md bg-white p-1.5">
            <Image
              src={`/providers/${slug}.svg`}
              alt=""
              width={24}
              height={24}
              unoptimized
              className="size-6 object-contain"
            />
          </span>
          <span className="text-sm font-medium">{name}</span>
        </li>
      ))}
    </ul>
  );
}
