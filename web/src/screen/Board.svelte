<script lang="ts">
  import type { State } from "../lib/types";

  let { st }: { st: State } = $props();

  const turn = $derived(st.players.find((p) => p.id === st.turnPlayerId));
</script>

<div class="flex h-full flex-col gap-4 p-4">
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

  <!-- Сетка целиком задаётся паком: темы строками, стоимости столбцами. -->
  <div class="grid flex-1 gap-2" style="grid-template-rows: repeat({st.round?.themes.length ?? 1}, minmax(0, 1fr));">
    {#each st.round?.themes ?? [] as theme (theme.name)}
      <div class="grid items-stretch gap-2" style="grid-template-columns: minmax(8rem, 22%) repeat({theme.questions.length}, minmax(0, 1fr));">
        <div class="flex items-center rounded-xl bg-ink-3 px-3">
          <span class="line-clamp-2 text-sm font-bold uppercase leading-tight sm:text-base">
            {theme.name}
          </span>
        </div>

        {#each theme.questions as cell, i (i)}
          <div
            class="flex items-center justify-center rounded-xl border transition"
            class:border-line={!cell.taken}
            class:bg-ink-2={!cell.taken}
            class:border-transparent={cell.taken}
            class:bg-ink={cell.taken}
          >
            {#if !cell.taken}
              <span class="tv-price text-gold">{cell.price}</span>
            {/if}
          </div>
        {/each}
      </div>
    {/each}
  </div>
</div>
