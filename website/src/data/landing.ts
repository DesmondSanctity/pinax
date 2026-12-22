export type Example = {
  question: string;
  site: string;
  pages: number;
  foundAt: number;
  page: string;
  heading: string;
  wholeChars: number;
  readChars: number;
};

/** Real searches, measured with Pinax v0.9 in December 2026. foundAt is the page's place in the site's list. */
export const examples: readonly Example[] = [
  {
    question: 'How do I verify a Resend webhook?',
    site: 'Resend',
    pages: 435,
    foundAt: 128,
    page: 'Verify Webhooks Requests',
    heading: 'How to verify webhook requests',
    wholeChars: 4684,
    readChars: 2585,
  },
  {
    question: 'Does Convex retry failed functions?',
    site: 'Convex',
    pages: 517,
    foundAt: 78,
    page: 'Scheduled Functions',
    heading: 'Error handling',
    wholeChars: 8774,
    readChars: 700,
  },
  {
    question: 'How do I check a Mono webhook?',
    site: 'Mono',
    pages: 84,
    foundAt: 82,
    page: 'Integration Guide',
    heading: 'Webhook Verification',
    wholeChars: 9863,
    readChars: 225,
  },
];

export type Step = {
  verb: string;
  command: string;
  body: string;
};

export const steps: readonly Step[] = [
  {
    verb: 'Add',
    command: 'pinax add stripe',
    body: 'Pick a name from the catalog or paste any docs URL. Pinax finds the pages through llms.txt or the sitemap, or by following links, and indexes their text on your machine.',
  },
  {
    verb: 'Serve',
    command: 'pinax serve',
    body: 'A local MCP server talks to your client over stdio. Pages are fetched live, so what your agent reads is what the docs site serves today.',
  },
  {
    verb: 'Use',
    command: 'search_pages, then get_page',
    body: 'Your client gets six focused tools. It searches the text of every page, fetches just the part it needs, and can see what changed. No vectors, no retraining.',
  },
];
