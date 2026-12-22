import type { APIRoute, GetStaticPaths } from 'astro';
import { getCollection } from 'astro:content';

export const getStaticPaths: GetStaticPaths = async () =>
  (await getCollection('docs')).map((entry) => ({ params: { slug: entry.id }, props: { entry } }));

/** The Markdown copy of a docs page, which llms.txt links to. */
export const GET: APIRoute = ({ props }) => {
  const { title, description } = props.entry.data;
  return new Response(`# ${title}\n\n${description}\n\n${props.entry.body.trim()}\n`);
};
