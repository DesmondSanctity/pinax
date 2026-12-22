export const site = {
  name: 'Pinax',
  tagline: 'Any docs site. A local MCP server.',
  url: 'https://pinax.dev',
  repo: 'https://github.com/desmondsanctity/pinax',
  releases: 'https://github.com/desmondsanctity/pinax/releases',
  brewTap: 'desmondsanctity/tap/pinax',
  description:
    'Pinax indexes a documentation site on your machine and gives it to your coding agent as six focused tools. Your agent finds the right page, then reads only the part it needs.',
} as const;

/** What people paste into their agent. The steps it follows are in public/install.md. */
export const installPrompt = `Install Pinax by following ${site.url}/install.md. Add the docs for this project and connect yourself to it.`;

/** The address of the page being built, without the .html of its file. */
export function pagePath(url: URL): string {
  return url.pathname.replace(/(\/index)?\.html$/, '') || '/';
}

export const nav = {
  top: [
    { label: 'Docs', href: '/docs/quick-start' },
    { label: 'Catalog', href: '/catalog' },
    { label: 'GitHub', href: site.repo, external: true },
  ],
} as const;
