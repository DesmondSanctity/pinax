<script lang="ts">
  import type { Example } from '~/data/landing';

  type Props = { examples: readonly Example[] };
  let { examples }: Props = $props();

  const width = 1152;
  const height = 392;
  const grow = 7;

  let picked = $state(1);
  const example = $derived(examples[picked]!);
  const art = $derived(draw(example));
  const share = $derived(Math.max(1, Math.round((example.readChars / example.wholeChars) * 100)));

  function rect(x: number, y: number, w: number, h: number) {
    return `M${x.toFixed(1)} ${y.toFixed(1)}h${w.toFixed(1)}v${h.toFixed(1)}h-${w.toFixed(1)}z`;
  }

  /** Lays out one tablet per page, and the larger one that was found with its line down. */
  function draw({ pages, foundAt }: Example) {
    const cols = Math.round(Math.sqrt((pages * 1.5 * width) / height));
    const cellW = width / cols;
    const cellH = height / Math.ceil(pages / cols);
    const gap = Math.min(cellW * 0.24, 8);
    const w = cellW - gap;
    const h = cellH - gap;
    const at = (k: number) => [(k % cols) * cellW + gap / 2, Math.floor(k / cols) * cellH] as const;

    let field = '';
    for (let k = 0; k < pages; k++) {
      if (k !== foundAt) field += rect(...at(k), w, h);
    }
    const [x, y] = at(foundAt);
    const left = Math.max(2, x - grow);
    const right = Math.min(width - 2, x + w + grow);
    return {
      field,
      found: rect(left, Math.max(2, y - grow), right - left, h + grow * 2),
      line: rect(x + w / 2 - 5, y + h / 2, 10, 430 - y),
    };
  }

  const count = (n: number) => n.toLocaleString('en-US');
</script>

<div class="container-page flex flex-wrap items-center gap-3 pb-5">
  <p class="mr-3 font-medium">Ask a question</p>
  {#each examples as { question }, i}
    <button
      type="button"
      class="question"
      aria-pressed={i === picked}
      onclick={() => (picked = i)}
    >
      {question}
    </button>
  {/each}
</div>

<div class="container-page">
  <svg
    role="img"
    aria-label={`${example.pages} small tablets, one for each page of the ${example.site} docs. The page with the answer is highlighted.`}
    viewBox="0 0 1152 420"
    class="block h-auto w-full"
  >
    <path d={art.field} fill="var(--color-primary)" />
    {#key picked}
      <path class="line" d={art.line} />
      <path class="found" d={art.found} />
    {/key}
  </svg>
</div>

<div class="bg-found" aria-live="polite">
  <div class="container-page grid gap-x-16 gap-y-8 pt-10 pb-12 md:grid-cols-2">
    <div>
      <p class="mb-2">Found in {count(example.pages)} pages of {example.site} docs</p>
      <h2 class="display-2">{example.heading}</h2>
      <p class="mt-3">A section of the page “{example.page}”</p>
    </div>
    <div class="flex flex-col justify-end gap-4">
      <div>
        <p class="mb-1.5">The whole page: {count(example.wholeChars)} characters</p>
        <div class="bg-primary h-5"></div>
      </div>
      <div>
        <p class="mb-1.5 font-semibold">
          What your agent reads: {count(example.readChars)} characters
        </p>
        <div class="border-primary h-5 border-2 bg-white" style:width={`${share}%`}></div>
      </div>
    </div>
  </div>
</div>

<style>
  .question {
    min-height: 44px;
    padding: 8px 16px;
    border: 1px solid var(--color-primary);
    text-align: left;
  }
  .question:hover {
    background: var(--color-panel);
  }
  .question[aria-pressed='true'] {
    background: var(--color-found);
  }
  .line,
  .found {
    fill: var(--color-found);
    stroke: var(--color-bg);
    stroke-width: 3;
    transform-box: fill-box;
  }
  .line {
    transform-origin: top;
    animation: drop 320ms ease-out;
  }
  .found {
    transform-origin: center;
    animation: rise 180ms ease-out;
  }
  @keyframes drop {
    from {
      transform: scaleY(0);
    }
  }
  @keyframes rise {
    from {
      transform: scale(0.5);
    }
  }
</style>
