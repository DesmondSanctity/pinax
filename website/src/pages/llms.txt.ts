import type { APIRoute } from 'astro';
import { getCollection } from 'astro:content';
import { docsGroups } from '~/data/docsNav';
import { site } from '~/lib/site';

/** Lists the docs for agents, in the format described at llmstxt.org. */
export const GET: APIRoute = async () => {
  const entries = new Map((await getCollection('docs')).map((entry) => [entry.id, entry.data]));
  const groups = docsGroups.map(({ label, items }) => {
    const links = items.map(
      ({ slug }) =>
        `- [${entries.get(slug)?.title}](${site.url}/docs/${slug}.md): ${entries.get(slug)?.description}`,
    );
    return `## ${label}\n\n${links.join('\n')}\n`;
  });
  const install = `To install Pinax for someone, follow ${site.url}/install.md`;
  return new Response(
    `# ${site.name}\n\n> ${site.description}\n\n${install}\n\n${groups.join('\n')}`,
  );
};
