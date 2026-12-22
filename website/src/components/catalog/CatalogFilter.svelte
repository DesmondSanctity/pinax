<script lang="ts">
  type Props = { tags: readonly string[]; total: number };
  let { tags, total }: Props = $props();

  let query = $state('');
  let selected: Set<string> = $state(new Set());
  let visible = $state(total);

  function toggle(tag: string) {
    const next = new Set(selected);
    if (next.has(tag)) next.delete(tag);
    else next.add(tag);
    selected = next;
  }

  function clear() {
    query = '';
    selected = new Set();
  }

  function apply() {
    const q = query.trim().toLowerCase();
    const sel = selected;
    let count = 0;
    document.querySelectorAll<HTMLElement>('[data-catalog-card]').forEach((el) => {
      const search = (el.dataset['search'] ?? '').toLowerCase();
      const cardTags = (el.dataset['tags'] ?? '').split(' ').filter(Boolean);
      const matchSearch = q === '' || search.includes(q);
      const matchTags = sel.size === 0 || cardTags.some((t) => sel.has(t));
      const show = matchSearch && matchTags;
      el.hidden = !show;
      if (show) count++;
    });
    visible = count;
    const empty = document.querySelector<HTMLElement>('[data-catalog-empty]');
    if (empty) empty.hidden = count > 0;
  }

  $effect(() => {
    void query;
    void selected;
    apply();
  });

  const hasFilter = $derived(query.trim() !== '' || selected.size > 0);
</script>

<div class="flex flex-col gap-4">
  <div class="flex max-w-xl">
    <input
      type="search"
      bind:value={query}
      placeholder="Search by name, tag or address"
      aria-label="Search the catalog"
    />
    {#if hasFilter}
      <button type="button" class="clear" onclick={clear}>Clear</button>
    {/if}
  </div>

  <div class="flex flex-wrap gap-2" role="group" aria-label="Filter by tag">
    {#each tags as tag}
      <button type="button" class="tag" aria-pressed={selected.has(tag)} onclick={() => toggle(tag)}>
        {tag}
      </button>
    {/each}
  </div>

  <p role="status">Showing {visible} of {total} sites</p>
</div>

<style>
  input {
    flex: 1;
    min-width: 0;
    min-height: 52px;
    padding: 0 16px;
    border: 1px solid var(--color-primary);
  }
  .clear {
    padding: 0 16px;
    color: var(--color-primary);
    text-decoration: underline;
    text-underline-offset: 0.25em;
  }
  .tag {
    min-height: 36px;
    padding: 0 12px;
    border: 1px solid var(--color-hairline);
    font-size: 16px;
  }
  .tag:hover {
    border-color: var(--color-primary);
  }
  .tag[aria-pressed='true'] {
    border-color: var(--color-primary);
    background: var(--color-found);
  }
</style>
