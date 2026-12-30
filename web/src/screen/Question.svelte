<script lang="ts">
  import { theme } from "../lib/theme.svelte";
  import Buddy from "../ui/Buddy.svelte";
  import MediaGroup from "./MediaGroup.svelte";
  import Speech from "./Speech.svelte";
  import Timer from "../ui/Timer.svelte";
  import type { Game } from "../lib/game.svelte";
  import type { State } from "../lib/types";

  let { game, st }: { game: Game; st: State } = $props();

  const cur = $derived(st.current!);
  const revealing = $derived(st.phase === "reveal" || st.phase === "dispute");
  const atoms = $derived(cur.reveal ?? cur.scenario ?? []);

  const answerer = $derived(st.players.find((p) => p.id === cur.answererId));
  const hero = $derived(st.players.findIndex((p) => p.id === cur.answererId));
  const mood = $derived(cur.verdict === "wrong" ? -1 : cur.verdict ? 1 : 0);
  const length = $derived(atoms.reduce((n, a) => n + (a.text?.length ?? 0), 0));

  const status = $derived.by(() => {
    switch (st.phase) {
      case "questionShown":
        if (cur.speech) return "Слушаем вопрос";
        return cur.playbackId ? "Слушаем до конца трека" : "Читаем вопрос";
      case "buzzOpen":
        return "Жмите кнопку!";
      case "answering":
        return `Отвечает ${answerer?.name ?? ""}`;
      case "checking": return "Проверяем ответ…";
      case "judging":
        return `Ведущий принимает ответ ${answerer?.name ?? ""}`;
      case "dispute":
        return "Можно оспорить свой отклонённый ответ";
      case "voting":
        return `Засчитать ответ игрока ${answerer?.name ?? ""}?`;
      case "reveal":
        // Вердикт называется прямо: одного правильного ответа на экране мало,
        // по нему не понять, засчитали попытку или нет.
        if (cur.verdict === "half") return "Засчитана половина очков";
        if (cur.verdict === "correct") return "Ответ засчитан";
        if (cur.verdict === "wrong") return "Ответ не засчитан";
        return "Правильный ответ";
      default:
        return "";
    }
  });

  const timerLabel = $derived(st.phase === "buzzOpen" ? "до конца приёма ответов" : "");
</script>

<div class="question flex h-full flex-col gap-4 p-6" class:revealing
  class:compact={length > 100 || atoms.length > 1} class:long={length > 250}>
  {#if theme.gang}
    <div class="sidekick left"><Buddy index={hero < 0 ? 0 : hero} {mood} /></div>
    <div class="sidekick right"><Buddy index={hero === 2 ? 3 : 2} /></div>
  {/if}
  <header class="flex items-baseline justify-between gap-6">
    <div>
      <p class="topic text-lg uppercase tracking-wide text-muted">{cur.themeName}</p>
      {#if cur.special}
        <p class="text-sm text-gold">
          {cur.special === "auction" ? "аукцион" : "кот в мешке"} — в этой версии играется как обычный вопрос
        </p>
      {/if}
    </div>
    <p class="tv-price text-gold">{cur.price}</p>
  </header>

  <main class="flex flex-1 flex-col items-center justify-center gap-6 overflow-hidden text-center">
    {#if cur.reveal}
      <MediaGroup {game} {atoms} playbackId={cur.playbackId} />
    {:else}
      <MediaGroup {game} {atoms} playbackId={cur.speech ? undefined : cur.playbackId} question />
      {#if cur.speech && cur.playbackId}
        {#key cur.playbackId}
          <Speech {game} src={cur.speech} playbackId={cur.playbackId} speed={st.narration?.speed ?? 100} />
        {/key}
      {/if}
    {/if}

    {#if revealing && cur.answers?.length}
      <div class="pop card border-good/50 bg-good/10 px-8 py-5">
        <p class="text-lg uppercase tracking-wide text-muted">Правильный ответ</p>
        <p class="tv-question text-good">{cur.answers[0]}</p>
      </div>
    {/if}
  </main>

  <footer class="space-y-3">
    <p
      class="phase text-center text-2xl font-bold"
      class:text-gold={st.phase === "buzzOpen"}
      class:ring-live={st.phase === "buzzOpen"}
    >
      {status}
    </p>

    <!-- Введённый ответ и вердикт сверки видны всем: это и есть предмет спора.
         В раскрытии он остаётся рядом с правильным — так видно, из-за чего
         не засчитали. -->
    {#if cur.answerText}
      <p class="attempt text-center text-3xl">
        <span
          class="rounded-2xl px-5 py-2"
          class:bg-good={cur.verdict === "correct" || cur.verdict === "half"}
          class:text-ink={cur.verdict === "correct" || cur.verdict === "half"}
          class:bg-bad={cur.verdict === "wrong"}
        >
          «{cur.answerText}»
        </span>
      </p>
    {/if}

    {#if st.phase === "voting" && cur.vote}
      <div class="flex items-center justify-center gap-8 text-2xl">
        <span class="text-good">согласны {cur.vote.for}</span>
        <span class="text-muted">нужно {cur.vote.needed}</span>
        <span class="text-bad">против {cur.vote.against}</span>
        {#if cur.vote.pending?.length}
          <span class="text-muted">молчат {cur.vote.pending.length}</span>
        {/if}
      </div>
    {/if}

    <Timer remaining={game.remainingMs} progress={game.progress} label={timerLabel} />
  </footer>
</div>
