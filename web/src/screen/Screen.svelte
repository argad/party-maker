<script lang="ts">
  import { untrack } from "svelte";
  import { theme } from "../lib/theme.svelte";
  import { Game } from "../lib/game.svelte";
  import Board from "./Board.svelte";
  import Lobby from "./Lobby.svelte";
  import Over from "./Over.svelte";
  import Question from "./Question.svelte";
  import Scores from "./Scores.svelte";
  import Setup from "./Setup.svelte";

  let { code }: { code: string } = $props();

  // Комната живёт, пока жива эта вкладка: экран — её владелец.
  // Код комнаты за жизнь компонента не меняется — при переходе на другую
  // комнату App.svelte перерисовывает Screen целиком.
  const game = untrack(() => new Game(code, { role: "screen" }));

  $effect(() => {
    game.start();
    return () => game.stop();
  });

  const state = $derived(game.state);
  const inGame = $derived(
    state !== null && state.phase !== "setup" && state.phase !== "lobby",
  );
</script>

<svelte:window
  onbeforeunload={(e) => {
    // Закрытая вкладка = закрытая комната через минуту. Стоит переспросить.
    if (inGame) {
      e.preventDefault();
      e.returnValue = "";
    }
  }}
/>

<main class:screen-playing={inGame && !game.fatal} class="safe flex h-(--page-height) flex-col">
  {#if game.fatal}
    <div class="flex flex-1 flex-col items-center justify-center gap-4 p-8 text-center">
      <h2 class="tv-title text-bad">{game.fatal}</h2>
      <a class="btn-ghost" href="/">На главную</a>
    </div>
  {:else if !state}
    <div class="flex flex-1 items-center justify-center text-2xl text-muted">
      {game.live ? "Входим в комнату…" : "Подключаемся…"}
    </div>
  {:else}
    {#if !game.live}
      <!-- Пока экрана нет, комната стоит на паузе, а игроки ждут. -->
      <div class="bg-bad px-4 py-2 text-center font-semibold">
        Связь потеряна — восстанавливаем. Комната закроется, если не вернуться за минуту.
      </div>
    {/if}

    <div class="screen-stage min-h-0 flex-1 overflow-hidden">
      {#if state.phase === "setup"}
        <Setup {game} {code} />
      {:else if state.phase === "lobby"}
        <Lobby {game} st={state} {code} />
      {:else if state.phase === "gameOver"}
        <Over {game} st={state} />
      {:else if state.current}
        <Question {game} st={state} />
      {:else if state.phase === "roundOver"}
        <div class="flex h-full flex-col items-center justify-center gap-4 text-center">
          <p class="text-2xl text-muted">Раунд «{state.round?.name}» окончен</p>
          {#if state.nextRoundName}
            <p class="tv-title text-gold">Дальше — {state.nextRoundName}</p>
          {/if}
        </div>
      {:else}
        <Board {game} st={state} />
      {/if}
    </div>

    {#if inGame && !(theme.gang && state.phase === "gameOver")}
      <Scores {game} st={state} />
    {/if}
  {/if}
</main>
