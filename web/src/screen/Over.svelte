<script lang="ts">
  import { theme } from "../lib/theme.svelte";
  import Buddy, { tint } from "../ui/Buddy.svelte";
  import type { State } from "../lib/types";
  import type { Game } from "../lib/game.svelte";
  import BalanceButton from "./BalanceButton.svelte";

  let { st, game }: { st: State; game: Game } = $props();

  const table = $derived([...st.players].sort((a, b) => b.score - a.score));
  const winners = $derived(st.winnerIds ?? []);
</script>

<div class="finale flex h-full flex-col items-center justify-center gap-8 p-8 text-center">
  {#if theme.gang && winners.length === 1}
    <div class="champion"><Buddy index={st.players.indexOf(table[0])} mood={1} /></div>
  {/if}
  <h2 class="tv-title text-gold">
    {winners.length === 0 ? "Без победителя" : winners.length > 1 ? "Ничья" : "Победитель"}
  </h2>

  <p class="tv-question">
    {#if !winners.length}
      {st.final ? "Все финалисты остались без очков" : "Никто не вышел в финал"}
    {/if}
    {table
      .filter((p) => winners.includes(p.id))
      .map((p) => p.name)
      .join(", ")}
  </p>

  <ol class="w-full max-w-xl space-y-2">
    {#each table as p, i (p.id)}
      {@const index = st.players.indexOf(p)}
      {@const result = st.final?.players.find((entry) => entry.id === p.id)}
      <li
        style:--tint={tint(index)}
        class="card flex items-center justify-between px-6 py-4 text-2xl"
        class:border-gold={winners.includes(p.id)}
      >
        <span class="flex items-center gap-4">
          <span class="w-8 text-muted">{i + 1}</span>
          {#if theme.gang}<BalanceButton {game} player={p} {index} />{/if}
          <span class="font-semibold" title={p.name}>{p.name}</span>
        </span>
        <span class="font-black tabular-nums" class:text-bad={p.score < 0}>
          {#if result}
            <small class="mr-2" class:text-good={result.verdict === "correct"} class:text-bad={result.verdict === "wrong"}>
              ({result.verdict === "correct" ? "+" : "−"}{result.bet})
            </small>
          {/if}
          {p.score}
        </span>
      </li>
    {/each}
  </ol>
</div>
