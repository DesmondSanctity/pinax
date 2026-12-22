export type Client = {
  label: string;
  docsHref: string;
};

export const clients: readonly Client[] = [
  { label: 'Claude Code', docsHref: '/docs/clients/claude-code' },
  { label: 'Claude Desktop', docsHref: '/docs/clients/claude-desktop' },
  { label: 'OpenCode', docsHref: '/docs/clients/opencode' },
  { label: 'Cursor', docsHref: '/docs/clients/cursor' },
  { label: 'Windsurf', docsHref: '/docs/clients/windsurf' },
  { label: 'Cline', docsHref: '/docs/clients/cline' },
  { label: 'GitHub Copilot', docsHref: '/docs/clients/copilot' },
];
