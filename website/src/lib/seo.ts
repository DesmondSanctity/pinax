import { site } from './site';

export type SeoInput = {
  title?: string | undefined;
  description?: string | undefined;
  path?: string | undefined;
  image?: string | undefined;
};

export function buildSeo({ title, description, path = '/', image = '/og.png' }: SeoInput) {
  const named = title?.includes(site.name) ? title : `${title} — ${site.name}`;
  const fullTitle = title ? named : `${site.name} — ${site.tagline}`;
  return {
    title: fullTitle,
    description: description ?? site.description,
    canonical: new URL(path, site.url).toString(),
    ogImage: new URL(image, site.url).toString(),
  };
}

export function softwareApplicationJsonLd() {
  return {
    '@context': 'https://schema.org',
    '@type': 'SoftwareApplication',
    name: site.name,
    description: site.description,
    url: site.url,
    applicationCategory: 'DeveloperApplication',
    operatingSystem: 'macOS, Linux, Windows',
    offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
    license: 'https://opensource.org/licenses/MIT',
    downloadUrl: site.releases,
    sameAs: site.repo,
    image: new URL('/og.png', site.url).toString(),
  };
}

/** Tells search engines that a page belongs to the docs. */
export function breadcrumbJsonLd(title: string, slug: string) {
  const crumbs = [
    { name: 'Docs', path: '/docs/quick-start' },
    { name: title, path: `/docs/${slug}` },
  ];
  return {
    '@context': 'https://schema.org',
    '@type': 'BreadcrumbList',
    itemListElement: crumbs.map((crumb, i) => ({
      '@type': 'ListItem',
      position: i + 1,
      name: crumb.name,
      item: new URL(crumb.path, site.url).toString(),
    })),
  };
}
