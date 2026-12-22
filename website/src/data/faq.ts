export type FaqItem = {
  q: string;
  a: string;
};

export const faq: readonly FaqItem[] = [
  {
    q: 'What is Pinax?',
    a: 'A small Go CLI that turns any public documentation site into a local Model Context Protocol server. Run it once, point your MCP client at it, and the docs become live tools your agent can call, with no copy-pasting pages into chat.',
  },
  {
    q: 'Why MCP and not just RAG or a vector database?',
    a: 'Docs already have structure (headings, sitemaps, llms.txt). Pinax keeps that structure intact and searches it locally, then fetches the page live, so your agent reads the docs as they are today. No embeddings and no cloud. Run pinax refresh to pick up new pages.',
  },
  {
    q: 'Does Pinax send anything off my machine?',
    a: "Only the requests you'd make anyway, fetching pages from the docs site itself. No telemetry, no analytics, no first-party cloud. The MCP transport is stdio between Pinax and your client; the log UI is a localhost-only HTTP server. The one opt-in exception is the JS renderer: if you set JINA_API_KEY to unlock SPA support, the page URLs you index are proxied through Jina Reader (jina.ai) so it can execute JS and hand back HTML. Pass --renderer=off to stay fully first-party.",
  },
  {
    q: "Which docs sites work? Which don't?",
    a: 'Two tiers. Anything with a sitemap.xml or llms.txt that renders real HTML on the server works out of the box, and most popular dev docs land here. That includes many Next.js, Mintlify and ReadMe.io docs. Sites that only load their content in the browser work via the built-in renderer once you set JINA_API_KEY. The catalog page lists the sites we know index cleanly today; any URL with /, . or :// is a valid add target.',
  },
  {
    q: 'What about JS-heavy docs sites and SPAs?',
    a: 'Many need no setup: Pinax asks for Markdown first and can read the content Next.js streams into the HTML. For sites that only load their content in the browser, there is a pluggable renderer. When pinax add sees a page that is too sparse to be real static HTML, it automatically re-fetches via Jina Reader and records the choice in the manifest so pinax serve keeps using it. Bring your own free key from https://jina.ai/reader and export JINA_API_KEY (or set it in your MCP client env block). Pinax intentionally does not ship a shared key, so your rate limit stays yours and no ToS is bent. Prefer to skip SPAs? Pass --renderer=off.',
  },
  {
    q: "How do I add a docs site that isn't in the catalog?",
    a: 'Run pinax add <url> with any HTTPS URL. Pinax discovers structure on the fly. If you want it shipped in the curated catalog, open an issue or PR against internal/catalog/catalog.json and add the three required fields: displayName, url, tags.',
  },
  {
    q: 'Can I run it against private or auth-gated docs?',
    a: 'Not today. Pinax fetches as an anonymous HTTP client, so anything behind a login, an API key, or a session cookie is invisible to it. There is no built-in support for auth headers, bearer tokens, or cookie jars in the current release. If you need this, open an issue on the repo with your use case so it can be scoped.',
  },
  {
    q: 'How is it different from gitingest, repomix, or just downloading llms.txt?',
    a: 'Those tools concatenate or summarise content into one large blob. Pinax exposes structured tools like list_sections, search_pages, and get_page, so the agent fetches only the page or section it needs, when it needs it. No prompt-bloat, no out-of-date copies.',
  },
];
