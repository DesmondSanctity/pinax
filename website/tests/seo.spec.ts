import { test, expect } from '@playwright/test';

test('every page has its own address, title, description and social image', async ({ request }) => {
  const sitemap = await (await request.get('/sitemap-0.xml')).text();
  const paths = [...sitemap.matchAll(/<loc>https:\/\/pinax\.dev([^<]*)/g)].map((m) => m[1] || '/');
  expect(paths.length).toBeGreaterThan(17);

  const seen = { title: new Set(), description: new Set(), image: new Set() };
  for (const path of paths) {
    const res = await request.get(path, { maxRedirects: 0 });
    expect(res.status(), path).toBe(200);
    const html = await res.text();
    const read = (pattern: RegExp) => html.match(pattern)?.[1];

    const canonical = read(/rel="canonical" href="https:\/\/pinax\.dev([^"]*)"/);
    expect(canonical || '/', path).toBe(path);
    seen.title.add(read(/<title>([^<]+)/));
    seen.description.add(read(/name="description" content="([^"]+)/));

    const image = read(/og:image" content="https:\/\/pinax\.dev([^"]+)/);
    expect((await request.get(image!)).headers()['content-type'], path).toBe('image/png');
    seen.image.add(image);
  }
  for (const values of Object.values(seen)) expect(values.size).toBe(paths.length);
});

test('robots.txt and llms.txt lead to pages that exist', async ({ request }) => {
  expect(await (await request.get('/robots.txt')).text()).toContain('/sitemap-index.xml');
  const llms = await (await request.get('/llms.txt')).text();
  const links = [...llms.matchAll(/https:\/\/pinax\.dev(\/\S+?\.md)/g)].map((m) => m[1]!);
  expect(links.length).toBeGreaterThan(16);
  for (const link of links) {
    const res = await request.get(link);
    expect(res.status(), link).toBe(200);
    expect(await res.text(), link).toMatch(/^# /);
  }
});

test('the missing page is kept out of search', async ({ request }) => {
  const res = await request.get('/nope');
  expect(res.status()).toBe(404);
  expect(await res.text()).toContain('content="noindex"');
});
