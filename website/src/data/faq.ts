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
    a: 'It fetches pages from the docs sites you add. There is no telemetry, no analytics and no Pinax cloud. It talks to your client over stdio, and the optional HTTP server only answers your own computer unless you choose to share it. Two features use another service: Go packages are read from pkg.go.dev, and if you set JINA_API_KEY, pages that only load in a browser go through Jina Reader (jina.ai). Modules covered by your GOPRIVATE setting are never sent, and --renderer=off turns Jina off.',
  },
  {
    q: 'Which docs sites work, and which don’t?',
    a: 'Anything that puts its text in the HTML or offers Markdown works out of the box, and most popular developer docs do, including many Next.js, Mintlify and ReadMe.io sites. Sites that only load their content in the browser need your own JINA_API_KEY. The catalog lists the sites we know index cleanly, and you can add any other by its URL.',
  },
  {
    q: 'What about docs sites built as JavaScript apps?',
    a: 'Many need no setup: Pinax asks for Markdown first, and can read the content Next.js streams into the HTML. When a page has too little text to be complete, pinax add tries again through Jina Reader if you have set a key, and pinax serve keeps using it for that site. A free key comes with 10 million tokens, for non-commercial use only. To skip these sites, pass --renderer=off.',
  },
  {
    q: 'How do I add a docs site that isn’t in the catalog?',
    a: 'Run pinax add with its address, such as pinax add https://docs.example.com. If you want it in the catalog for everyone, open an issue, or a pull request against internal/catalog/catalog.json with its displayName, url and tags.',
  },
  {
    q: 'Can I use it with private docs?',
    a: 'Not today. Pinax reads pages without signing in, so anything behind a login, an API key or a session cookie is invisible to it. If you need this, open an issue with your use case so it can be scoped.',
  },
  {
    q: 'How is it different from gitingest, repomix, or downloading llms.txt?',
    a: 'Those combine or summarise content into one large file. Pinax gives your agent tools like list_sections, search_pages and get_page, so it fetches only the page or section it needs, when it needs it. Your context stays small and nothing goes out of date.',
  },
];
