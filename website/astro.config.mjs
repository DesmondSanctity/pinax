// @ts-check
import { defineConfig } from 'astro/config';
import mdx from '@astrojs/mdx';
import sitemap from '@astrojs/sitemap';
import svelte from '@astrojs/svelte';
import icon from 'astro-icon';
import tailwindcss from '@tailwindcss/vite';

// compressHTML keeps the spaces between inline elements, which Astro 7 drops by
// default. cssTarget keeps the vendor prefixes that older browsers need.
export default defineConfig({
  site: 'https://pinax.dev',
  trailingSlash: 'never',
  compressHTML: true,
  integrations: [mdx(), sitemap(), svelte(), icon()],
  vite: {
    plugins: [tailwindcss()],
    build: {
      cssTarget: ['chrome111', 'edge111', 'firefox114', 'safari16.4', 'ios16.4'],
    },
  },
  markdown: {
    shikiConfig: {
      theme: 'github-light-high-contrast',
      wrap: true,
    },
  },
});
