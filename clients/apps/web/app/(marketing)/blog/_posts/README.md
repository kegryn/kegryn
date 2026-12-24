# Blog posts

Create a directory named after the article slug and add a `page.mdx` file:

```mdx
---
title: Article title
description: Article summary
created_at: "2026-12-24"
draft: true
---

Article content.
```

Slugs must contain lowercase letters, numbers and hyphens. Metadata is discovered automatically. Drafts are visible only in development. Set `draft: false` to publish. An optional `cover` field can reference an asset under `/posts/blog/<slug>/` in the public directory.
