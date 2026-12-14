<script lang="ts">
  import { tint } from "../ui/Buddy.svelte";
  import type { State } from "../lib/types";

  import type { Game } from "../lib/game.svelte";

  let { game, st }: { game: Game; st: State } = $props();

  const turn = $derived(st.players.find((p) => p.id === st.turnPlayerId));
</script>

<div class="board flex h-full flex-col gap-4 p-4">
  <header class="flex items-baseline justify-between gap-4">
    <h2 class="tv-title">{st.round?.name ?? ""}</h2>
    <p class="text-xl">
      {#if turn}
        Выбирает <span class="font-bold text-gold">{turn.name}</span>
      {:else}
        Ждём игроков…
      {/if}
    </p>
  </header>

  <!-- Число тем и количество цен в каждой задаёт пак. -->
  <div class="stacks grid flex-1 gap-2" style:--themes={st.round?.themes.length ?? 1}>
    {#each st.round?.themes ?? [] as theme, ti (ti)}
      <div class="stack grid items-stretch gap-2" style:--tint={tint(ti)} style:--questions={theme.questions.length}>
        <div class="flex items-center rounded-xl bg-ink-3 px-3" title={theme.name}>
          <span class="line-clamp-2 text-sm font-bold uppercase leading-tight sm:text-base">
            {theme.name}
          </span>
        </div>

        {#each theme.questions as cell, i (i)}
          <button
            disabled={cell.taken || st.phase !== "pick"}
            aria-label={theme.name + ", " + cell.price}
            onclick={() => game.send({ t: "pick", themeIdx: ti, questionIdx: i })}
            class="flex items-center justify-center rounded-xl border transition"
            class:border-line={!cell.taken}
            class:bg-ink-2={!cell.taken}
            class:border-transparent={cell.taken}
            class:bg-ink={cell.taken}
          >
            {#if !cell.taken}
              <span class="tv-price text-gold">{cell.price}</span>
            {/if}
          </button>
        {/each}
      </div>
    {/each}
  </div>
</div>

<style>
  .stacks { grid-template-rows: var(--theme-rows, repeat(var(--themes), minmax(0, 1fr))); }
  .stack { grid-template-columns: var(--price-columns, minmax(8rem, 22%) repeat(var(--questions), minmax(0, 1fr))); }
</style>
