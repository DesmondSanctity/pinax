<script lang="ts">
  import { onMount } from 'svelte';

  type Result = {
    url: string;
    excerpt: string;
    meta: { title?: string };
  };

  let query = $state('');
  let results: Result[] = $state([]);
  let open = $state(false);
  let dialog: HTMLDialogElement | undefined = $state();
  let loading = $state(false);
  let unavailable = $state(false);
  let pagefind: { search: (q: string) => Promise<{ results: { data: () => Promise<Result> }[] }> } | null = null;

  async function ensureLoaded() {
    if (pagefind) return;
    try {
      const url = '/pagefind/pagefind.js';
      const mod = await import(/* @vite-ignore */ url);
      await mod.init?.();
      pagefind = mod;
    } catch {
      pagefind = null;
    }
  }

  async function run() {
    const q = query.trim();
    if (!q) {
      results = [];
      return;
    }
    loading = true;
    await ensureLoaded();
    if (!pagefind) {
      loading = false;
      unavailable = true;
      return;
    }
    unavailable = false;
    const search = await pagefind.search(q);
    const data = await Promise.all(search.results.slice(0, 8).map((r) => r.data()));
    results = data.map((r) => ({ ...r, url: r.url.replace(/\.html$/, '') }));
    loading = false;
  }

  $effect(() => {
    void query;
    run();
  });

  $effect(() => {
    if (open) dialog?.showModal();
    else dialog?.close();
  });

  onMount(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
        e.preventDefault();
        open = true;
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });
</script>

<button type="button" class="trigger" onclick={() => (open = true)}>
  Search the docs
  <kbd>⌘K</kbd>
</button>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog
  bind:this={dialog}
  aria-label="Search the docs"
  onclose={() => (open = false)}
  onclick={(e) => {
    if (e.target === dialog) open = false;
  }}
>
  <div class="bar">
    <input
      type="text"
      enterkeyhint="search"
      aria-label="Search the docs"
      placeholder="Search the docs"
      bind:value={query}
      autocomplete="off"
      spellcheck="false"
    />
    <button type="button" class="close" onclick={() => (open = false)}>Close</button>
  </div>
  <div class="results" aria-live="polite">
    {#if loading}
      <p class="hint">Searching…</p>
    {:else if unavailable}
      <p class="hint">Search couldn’t load. Reload the page to try again.</p>
    {:else if query.trim() === ''}
      <p class="hint">Type to search every page.</p>
    {:else if results.length === 0}
      <p class="hint">Nothing matches “{query}”. Try fewer or different words.</p>
    {:else}
      <ul>
        {#each results as r}
          <li>
            <a href={r.url}>
              <span class="title">{r.meta?.title ?? r.url}</span>
              <span class="excerpt">{@html r.excerpt}</span>
            </a>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</dialog>

<style>
  .trigger {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    min-height: 44px;
    padding: 0 14px;
    border: 1px solid var(--color-primary);
    font-size: 16px;
  }
  .trigger:hover {
    background: var(--color-panel);
  }
  kbd {
    font-size: 14px;
    color: var(--color-muted);
  }
  @media (hover: none) {
    kbd {
      display: none;
    }
  }
  dialog {
    width: min(620px, calc(100vw - 32px));
    max-width: none;
    margin: 12vh auto auto;
    padding: 0;
    background: var(--color-bg);
    color: var(--color-fg);
  }
  dialog::backdrop {
    background: rgb(14 26 61 / 60%);
  }
  .bar {
    display: flex;
    border-bottom: 1px solid var(--color-primary);
  }
  input {
    flex: 1;
    min-width: 0;
    min-height: 56px;
    padding: 0 20px;
    font-size: 18px;
  }
  input:focus-visible {
    outline-offset: -3px;
  }
  .close {
    padding: 0 20px;
    color: var(--color-primary);
    text-decoration: underline;
    text-underline-offset: 0.25em;
  }
  .results {
    max-height: 60vh;
    overflow-y: auto;
  }
  .hint {
    padding: 18px 20px;
  }
  li + li {
    border-top: 1px solid var(--color-hairline);
  }
  .results a {
    display: block;
    padding: 14px 20px;
    color: var(--color-fg);
  }
  .results a:hover {
    background: var(--color-panel);
  }
  .results a:focus-visible {
    outline-offset: -3px;
  }
  .title {
    display: block;
    font-weight: 600;
  }
  .excerpt {
    display: block;
    font-size: 16px;
    line-height: 1.45;
  }
  .excerpt :global(mark) {
    background: var(--color-found);
    color: inherit;
  }
</style>
