<script lang="ts">
  // Отсчёт рисуется от присланного остатка и тикает локально: тики по сети
  // не гоняются, а часы телефона в расчёте не участвуют.
  let {
    remaining,
    progress,
    label = "",
  }: { remaining: number; progress: number; label?: string } = $props();

  const seconds = $derived(Math.ceil(remaining / 1000));
  const hot = $derived(remaining > 0 && remaining <= 3000);
</script>

{#if remaining > 0}
  <div class="timer flex items-center gap-3" class:hot>
    {#if label}
      <span class="text-sm text-muted">{label}</span>
    {/if}
    <div class="h-2 flex-1 overflow-hidden rounded-full bg-ink-3">
      <div
        class="h-full rounded-full transition-[width] duration-100 ease-linear"
        class:bg-gold={!hot}
        class:bg-bad={hot}
        style="width: {Math.max(0, (1 - progress) * 100)}%"
      ></div>
    </div>
    <span
      class="w-10 text-right font-mono text-lg font-bold tabular-nums"
      class:text-bad={hot}
    >
      {seconds}
    </span>
  </div>
{/if}
