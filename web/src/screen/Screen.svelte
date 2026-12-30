<script lang="ts">
  import { untrack } from "svelte";
  import { theme } from "../lib/theme.svelte";
  import quizLoop from "../assets/quiz-loop.wav";
  import { Game } from "../lib/game.svelte";
  import Board from "./Board.svelte";
  import Final from "./Final.svelte";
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
  let soundtrack: HTMLAudioElement;
  const musicEnabled = $derived.by(() => {
    if (!state || !game.live || game.fatal || state.paused) return false;
    if (state.phase === "pick" || state.phase === "finalEliminate" || state.phase === "finalBet") return true;
    const question = state.current;
    if (!question || question.speech) return false;
    const hasMedia = (atoms: typeof question.scenario) =>
      atoms?.some(({ kind }) => kind === "audio" || kind === "video");
    const showingAnswer = ["dispute", "reveal", "voting"].includes(state.phase);
    return !hasMedia(question.scenario) && !(showingAnswer && hasMedia(question.reveal));
  });

  function playMusic() {
    if (musicEnabled && soundtrack.paused) {
      soundtrack.volume = 0.4;
      void soundtrack.play().catch(() => {});
    }
  }

  $effect(() => {
    if (musicEnabled) playMusic();
    else soundtrack.pause();
  });
  const inGame = $derived(
    state !== null && state.phase !== "setup" && state.phase !== "lobby",
  );
</script>

<svelte:window
  onclick={playMusic}
  onkeydown={playMusic}
  onbeforeunload={(e) => {
    // Закрытая вкладка = закрытая комната через минуту. Стоит переспросить.
    if (inGame) {
      e.preventDefault();
      e.returnValue = "";
    }
  }}
/>

<audio bind:this={soundtrack} src={quizLoop} loop preload="none"></audio>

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

    <div class="screen-stage min-h-0 flex-1 overflow-hidden" class:col-span-full={state.final && state.phase !== "gameOver"}>
      {#if state.phase === "setup"}
        <Setup {game} {code} />
      {:else if state.phase === "lobby"}
        <Lobby {game} st={state} {code} />
      {:else if state.phase === "gameOver"}
        <Over {game} st={state} />
      {:else if state.final}
        <Final {game} st={state} final={state.final} />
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

    {#if inGame && (state.phase === "gameOver" ? !theme.gang : !state.final)}
      <Scores {game} st={state} />
    {/if}
  {/if}
</main>
