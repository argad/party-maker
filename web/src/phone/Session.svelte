<script lang="ts">
  import { untrack } from "svelte";
  import { Game } from "../lib/game.svelte";
  import Host from "./Host.svelte";
  import Final from "./Final.svelte";
  import Player from "./Player.svelte";
  import type { Role } from "../lib/types";

  let {
    code,
    role,
    name,
    onLeave,
  }: { code: string; role: Role; name: string; onLeave: () => void } = $props();

  // Компонент пересоздаётся через {#key} при смене роли или имени, поэтому
  // начальных значений достаточно — untrack говорит об этом явно.
  const game = untrack(() => new Game(code, { role, name }));

  $effect(() => {
    game.start();
    return () => game.stop();
  });

  const state = $derived(game.state);
</script>

<div class="handset safe">
  {#if game.fatal}
    <div class="flex min-h-(--page-height) flex-col items-center justify-center gap-4 p-6 text-center">
      <p class="text-xl font-bold text-bad">{game.fatal}</p>
      <button
        class="btn-ghost"
        onclick={() => {
          // Токен не сохранился — возвращаться некуда, начинаем заново.
          localStorage.removeItem(game.storageKey);
          onLeave();
        }}
      >
        Попробовать снова
      </button>
    </div>
  {:else if !state}
    <div class="flex min-h-(--page-height) items-center justify-center text-muted">
      {game.live ? "Входим…" : "Подключаемся…"}
    </div>
  {:else}
    {#if !game.live}
      <div class="sticky top-0 z-10 bg-bad px-4 py-2 text-center text-sm font-semibold">
        Нет связи — восстанавливаем
      </div>
    {/if}

    {#if state.final && state.phase !== "gameOver"}
      <Final {game} st={state} final={state.final} />
    {:else if game.self?.role === "host"}
      <Host {game} st={state} />
    {:else}
      <Player {game} st={state} me={game.self?.playerId ?? ""} />
    {/if}
  {/if}
</div>
