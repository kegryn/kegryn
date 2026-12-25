# Kegryn Web

Marketing website and brand asset renderer.

## Development

From the repository root:

```sh
cd clients
bun install
cd apps/web
bun run dev
```

The development server runs at http://localhost:3000. Validate changes with `bun run typecheck` and `bun run build`.

## Brand assets

Public guidelines are available at `/brand`. Social assets are generated on demand for manual download and upload. All endpoints use GET.

| Asset                 | Endpoint                             | Format | Dimensions        |
| --------------------- | ------------------------------------ | ------ | ----------------- |
| Light symbol          | `/api/brand/symbol?theme=dark`       | SVG    | 100 × 100 viewBox |
| Dark symbol           | `/api/brand/symbol?theme=light`      | SVG    | 100 × 100 viewBox |
| Logo                  | `/api/brand/logo?format=svg`         | SVG    | 420 × 120 viewBox |
| Logo                  | `/api/brand/logo?format=png`         | PNG    | 1000 × 320        |
| Favicon               | `/api/brand/favicon`                 | PNG    | 64 × 64           |
| Profile picture       | `/api/brand/avatar`                  | PNG    | 1024 × 1024       |
| X cover               | `/api/brand/cover?platform=x`        | PNG    | 1500 × 500        |
| LinkedIn cover        | `/api/brand/cover?platform=linkedin` | PNG    | 1128 × 191        |
| GitHub social preview | `/api/brand/cover?platform=github`   | PNG    | 1280 × 640        |
| Announcement          | `/api/brand/announcement`            | PNG    | 1200 × 1200       |
| Open Graph            | `/api/brand/og?page=home`            | PNG    | 1200 × 630        |
| Blog article          | `/api/brand/article?post=SLUG`       | PNG    | 1200 × 630        |
| Blog Open Graph       | `/api/brand/og?post=SLUG`            | PNG    | 1200 × 630        |

### Parameters

- `theme=dark|light`: every asset; defaults to dark. Dark uses a light mark on a dark background; light uses a dark mark on a light background. SVG symbol and logo backgrounds are transparent.
- `format=png|svg`: logo only; defaults to PNG. SVG wordmarks embed Instrument Sans rather than outlined glyphs.
- `platform=x|linkedin|github`: cover only; defaults to X.
- `page`: Open Graph preset; defaults to home.
- `post`: published blog slug for article or Open Graph images. Replace SLUG with a published slug. Do not combine page and post.

Unknown or duplicate parameters are rejected.

### Open Graph presets

Each returns a 1200 × 630 PNG.

- `/api/brand/og?page=home`
- `/api/brand/og?page=architecture`
- `/api/brand/og?page=security`
- `/api/brand/og?page=pricing`
- `/api/brand/og?page=brand`
- `/api/brand/og?page=blog`
- `/api/brand/og?page=changelog`
- `/api/brand/og?page=compare`
- `/api/brand/og?page=benchmarks`
- `/api/brand/og?page=about`
- `/api/brand/og?page=compare-vapi`
- `/api/brand/og?page=compare-retell`
- `/api/brand/og?page=compare-bland`
- `/api/brand/og?page=compare-livekit`
- `/api/brand/og?page=compare-pipecat`

### Download examples

```sh
curl -fL 'http://localhost:3000/api/brand/avatar' -o kegryn-avatar.png
curl -fL 'http://localhost:3000/api/brand/cover?platform=x' -o kegryn-x.png
curl -fL 'http://localhost:3000/api/brand/cover?platform=linkedin' -o kegryn-linkedin.png
curl -fL 'http://localhost:3000/api/brand/cover?platform=github' -o kegryn-github.png
curl -fL 'http://localhost:3000/api/brand/announcement?theme=light' -o kegryn-announcement-light.png
```

### Caching

Successful responses use:

```http
Cache-Control: public, max-age=3600, s-maxage=86400, stale-while-revalidate=3600
```

Invalid requests use `no-store`. URLs are unversioned. Browser, CDN and social platform caches may delay updates.

### Implementation

- `app/api/brand/[asset]/route.ts`: request validation and dispatch.
- `components/brand/`: image templates.
- `lib/brand/`: fonts, palette, presets and rendering.
- `../../packages/ui/src/lib/brand.ts`: shared Passage geometry.
