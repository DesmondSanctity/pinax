# Pinax website

Marketing + docs site for [Pinax](https://github.com/desmondsanctity/pinax),
deployed at https://pinax.dev when `main` changes.

## Stack

- **Astro 7** — content-first, near-zero JS by default
- **Tailwind CSS v4** — CSS-first config via `@theme` in `src/styles/tokens.css`
- **Svelte 5** — used only for client islands (landing page demo, copy buttons, search, catalog filter)
- **MDX + content collections** — docs authored in `src/content/docs/`
- **Pagefind** — static post-build search index
- **pnpm** — package manager

Needs Node 22.23.4 or newer. `.node-version` sets the one Cloudflare uses.

## Develop

```sh
pnpm install
pnpm dev          # http://localhost:4321
pnpm check        # astro check + prettier --check
pnpm build        # astro build + pagefind
pnpm preview
pnpm test:smoke   # Playwright checks
```

## Layout

```
src/
  layouts/       BaseLayout, DocsLayout
  components/    nav/, marketing/, docs/, catalog/, primitives/, icons/
  content.config.ts  zod schema for the docs collection
  content/
    docs/        MDX pages mirroring /docs IA
  data/          catalog.ts (imports ../../internal/catalog/catalog.json), clients.ts
  lib/           site.ts, seo.ts
  pages/         index.astro, catalog.astro, docs/, 404.astro
  styles/        globals.css, tokens.css
public/          install.md, robots.txt, _redirects, icons, og.png and og/ (social images)
```

The catalog page imports `../../../internal/catalog/catalog.json` directly,
so it can never drift from the CLI's embedded copy.

## Design

One tablet stands for one docs page, and coral (`--color-found`) marks what is found
or selected. Use it for nothing else. Corners are square, nothing has a shadow, and
large headings are light. The colours, fonts and sizes are in `src/styles/`.

`public/install.md` is what the install prompt sends agents to. Test its commands when
you change them, and keep the prompt in `src/lib/site.ts`, the quick start and the
main README the same.

## Deploy

Cloudflare Pages, build command `pnpm install --frozen-lockfile && pnpm build`,
output directory `dist/`. PR previews enabled.

## Search and social previews

Each page has its own title, description and social image, and `tests/seo.spec.ts`
checks that they exist. After adding a docs page, or changing its title or
description, run `pnpm run og:render` to redraw the images.

`/llms.txt` lists the docs for agents and links to a Markdown copy of each page.
Both are generated from the same files as the website.
