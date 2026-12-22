<script lang="ts">
  type Props = { text: string; label?: string; primary?: boolean };
  let { text, label = 'Copy', primary = false }: Props = $props();
  let status: 'idle' | 'copied' | 'failed' = $state('idle');
  let timer: ReturnType<typeof setTimeout> | undefined;

  const shown = $derived(
    status === 'copied' ? 'Copied' : status === 'failed' ? 'Select it to copy' : label,
  );

  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      status = 'copied';
    } catch {
      status = 'failed';
    }
    clearTimeout(timer);
    timer = setTimeout(() => (status = 'idle'), 2500);
  }
</script>

<button
  type="button"
  onclick={copy}
  aria-label={primary ? shown : status === 'idle' ? `Copy ${text}` : shown}
  class={primary ? 'btn-primary' : 'copy-btn'}
>
  {shown}
</button>
<span class="sr-only" role="status">{status === 'idle' ? '' : shown}</span>

<style>
  .copy-btn {
    flex: none;
    min-height: 44px;
    padding: 0 14px;
    font-size: 15px;
    color: var(--color-primary);
    text-decoration: underline;
    text-underline-offset: 0.25em;
  }
  .copy-btn:hover {
    color: var(--color-primary-hover);
  }
</style>
