<script lang="ts">
  import { tint } from "../ui/Buddy.svelte";
  import BalanceButton from "./BalanceButton.svelte";
  import type { GameEvent, State } from "../lib/types";
  import type { Game } from "../lib/game.svelte";

  let { game, st }: { game: Game; st: State } = $props();

  // Всплывающие «+500» живут отдельно от состояния: снапшот описывает,
  // как есть, а анимации нужен факт перехода.
  let flash = $state<Record<string, number>>({});

  $effect(() =>
    game.onEvent((e: GameEvent) => {
      if (e.kind !== "scoreChanged" || !e.playerId || !e.delta) return;
      const id = e.playerId;
      flash = { ...flash, [id]: e.delta };
      setTimeout(() => {
        const { [id]: _drop, ...rest } = flash;
        flash = rest;
      }, 1600);
    }),
  );
</script>

<ul class="scoreboard flex items-stretch justify-center gap-3 border-t border-line bg-ink-2/60 p-3">
  {#each st.players as p, i (p.id)}
    <li
      style:--tint={tint(i)}
      class:playing={p.id === (st.current?.answererId ?? st.turnPlayerId)}
      class="relative min-w-32 flex-1 rounded-2xl px-4 py-3 text-center transition"
      class:bg-gold={p.id === st.turnPlayerId}
      class:text-ink={p.id === st.turnPlayerId}
      class:bg-ink-3={p.id !== st.turnPlayerId}
      class:opacity-40={!p.connected}
      class:ring-2={p.id === st.current?.answererId}
      class:ring-accent={p.id === st.current?.answererId}
    >
      <p class="truncate text-sm font-semibold" title={p.name}>{p.name}</p>
      <p class="text-2xl font-black tabular-nums" class:text-bad={p.score < 0}>
        {p.score}
      </p>
      <BalanceButton {game} player={p} index={i} mood={flash[p.id]} />

      {#if flash[p.id]}
        <span
          class="pop absolute -top-4 left-1/2 -translate-x-1/2 text-xl font-black"
          class:text-good={flash[p.id] > 0}
          class:text-bad={flash[p.id] < 0}
        >
          {flash[p.id] > 0 ? "+" : ""}{flash[p.id]}
        </span>
      {/if}
    </li>
  {/each}
  {#if st.current && !st.paused}
    <li class="skip flex items-center">
      <button class="btn-ghost" onclick={() => game.send({ t: "skip" })}>Скип</button>
    </li>
  {/if}
</ul>
