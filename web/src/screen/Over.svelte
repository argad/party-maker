<script lang="ts">
  import type { State } from "../lib/types";

  let { st }: { st: State } = $props();

  const table = $derived([...st.players].sort((a, b) => b.score - a.score));
  const winners = $derived(st.winnerIds ?? []);
</script>

<div class="flex h-full flex-col items-center justify-center gap-8 p-8 text-center">
  <h2 class="tv-title text-gold">
    {winners.length > 1 ? "Ничья" : "Победитель"}
  </h2>

  <p class="tv-question">
    {table
      .filter((p) => winners.includes(p.id))
      .map((p) => p.name)
      .join(", ")}
  </p>

  <ol class="w-full max-w-xl space-y-2">
    {#each table as p, i (p.id)}
      <li
        class="card flex items-center justify-between px-6 py-4 text-2xl"
        class:border-gold={winners.includes(p.id)}
      >
        <span class="flex items-center gap-4">
          <span class="w-8 text-muted">{i + 1}</span>
          <span class="font-semibold">{p.name}</span>
        </span>
        <span class="font-black tabular-nums" class:text-bad={p.score < 0}>{p.score}</span>
      </li>
    {/each}
  </ol>
</div>
