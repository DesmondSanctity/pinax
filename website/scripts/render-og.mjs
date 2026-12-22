// Renders the social images from scripts/og.html at 1200×630: public/og.png for
// the home page, and one in public/og/ for the catalog and each docs page. Also
// renders public/apple-touch-icon.png.
// Run it after adding a docs page or changing its title or description:
// pnpm run og:render
import { chromium } from 'playwright';
import { mkdir, readFile, readdir } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const docs = join(root, 'src/content/docs');

async function docsPage(file) {
  const text = await readFile(join(docs, file), 'utf8');
  const field = (name) => text.match(new RegExp(`^${name}: (.*)$`, 'm'))[1];
  return {
    out: `og/docs/${file.replace(/\.mdx$/, '.png')}`,
    title: field('title'),
    description: field('description'),
  };
}

const files = (await readdir(docs, { recursive: true })).filter((f) => f.endsWith('.mdx'));
const images = [
  { out: 'og.png' },
  {
    out: 'og/catalog.png',
    title: 'The docs catalog',
    description: 'Developer docs you can add by name, from Next.js to Django.',
  },
  ...(await Promise.all(files.map(docsPage))),
];

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1200, height: 630 } });
for (const { out, ...text } of images) {
  const path = join(root, 'public', out);
  await mkdir(dirname(path), { recursive: true });
  await page.goto(`file://${root}/scripts/og.html?${new URLSearchParams(text)}`);
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path });
}

const mark = await readFile(join(root, 'public/favicon.svg'), 'utf8');
await page.setViewportSize({ width: 180, height: 180 });
await page.setContent(
  `<style>body{margin:0;background:#fff;display:grid;place-items:center;height:180px}svg{width:120px;height:120px}</style>${mark}`,
);
await page.screenshot({ path: join(root, 'public/apple-touch-icon.png') });
await browser.close();
console.log(`wrote ${images.length} social images`);
