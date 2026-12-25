import { Button } from "@kegryn/ui/components/button";
import { Section } from "@/components/layout/section";

const assets = [
  {
    title: "Profile image",
    path: "avatar",
    query: "",
    dimensions: "1024 × 1024",
    ratio: "1 / 1",
  },
  {
    title: "X cover",
    path: "cover",
    query: "?platform=x",
    dimensions: "1500 × 500",
    ratio: "3 / 1",
  },
  {
    title: "LinkedIn cover",
    path: "cover",
    query: "?platform=linkedin",
    dimensions: "1128 × 191",
    ratio: "1128 / 191",
  },
  {
    title: "GitHub social preview",
    path: "cover",
    query: "?platform=github",
    dimensions: "1280 × 640",
    ratio: "2 / 1",
  },
  {
    title: "Open Graph",
    path: "og",
    query: "",
    dimensions: "1200 × 630",
    ratio: "1200 / 630",
  },
  {
    title: "Announcement",
    path: "announcement",
    query: "",
    dimensions: "1200 × 1200",
    ratio: "1 / 1",
  },
] as const;

export function AssetGallery() {
  return (
    <Section title="Brand assets" className="border-t">
      <div className="grid gap-stack md:grid-cols-2">
        {assets.map((asset) => {
          const url = `/api/brand/${asset.path}${asset.query}`;
          return (
            <figure key={asset.title} className="flex min-w-0 flex-col gap-3">
              <img
                src={url}
                alt={asset.title}
                loading="lazy"
                className="w-full rounded-lg border object-contain"
                style={{ aspectRatio: asset.ratio }}
              />
              <figcaption className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <h3 className="font-medium">{asset.title}</h3>
                  <p className="text-sm text-muted-foreground">
                    {asset.dimensions} · PNG
                  </p>
                </div>
                <div className="flex gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    render={
                      <a
                        href={
                          url + (url.includes("?") ? "&" : "?") + "theme=dark"
                        }
                        download
                      />
                    }
                    nativeButton={false}
                  >
                    Dark
                  </Button>
                  <Button
                    variant="outline"
                    size="sm"
                    render={
                      <a
                        href={
                          url + (url.includes("?") ? "&" : "?") + "theme=light"
                        }
                        download
                      />
                    }
                    nativeButton={false}
                  >
                    Light
                  </Button>
                </div>
              </figcaption>
            </figure>
          );
        })}
      </div>
    </Section>
  );
}
