export type Client = {
  label: string;
  icon: string;
  docsHref: string;
};

export const clients: readonly Client[] = [
  { label: 'Claude Code', icon: 'simple-icons:claudecode', docsHref: '/docs/clients/claude-code' },
  {
    label: 'Claude Desktop',
    icon: 'simple-icons:claude',
    docsHref: '/docs/clients/claude-desktop',
  },
  { label: 'OpenCode', icon: 'simple-icons:opencode', docsHref: '/docs/clients/opencode' },
  { label: 'Cursor', icon: 'simple-icons:cursor', docsHref: '/docs/clients/cursor' },
  { label: 'Windsurf', icon: 'simple-icons:windsurf', docsHref: '/docs/clients/windsurf' },
  { label: 'Cline', icon: 'simple-icons:cline', docsHref: '/docs/clients/cline' },
  {
    label: 'GitHub Copilot',
    icon: 'simple-icons:githubcopilot',
    docsHref: '/docs/clients/copilot',
  },
];
