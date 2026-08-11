<script lang="ts">
  import Media from "../ui/Media.svelte";
  import Timer from "../ui/Timer.svelte";
  import type { Game } from "../lib/game.svelte";
  import type { State } from "../lib/types";

  let { game, st }: { game: Game; st: State } = $props();

  const cur = $derived(st.current!);
  const revealing = $derived(st.phase === "reveal");
  const atoms = $derived(revealing ? (cur.reveal ?? cur.scenario ?? []) : (cur.scenario ?? []));

  const answerer = $derived(st.players.find((p) => p.id === cur.answererId));

  const status = $derived.by(() => {
    switch (st.phase) {
      case "questionShown":
        return "Читаем вопрос";
      case "buzzOpen":
        return "Жмите кнопку!";
      case "answering":
        return `Отвечает ${answerer?.name ?? ""}`;
      case "judging":
        return `Ведущий принимает ответ ${answerer?.name ?? ""}`;
      case "voting":
        return "Голосуем";
      case "reveal":
        return "Правильный ответ";
      default:
        return "";
    }
  });

  const timerLabel = $derived(st.phase === "buzzOpen" ? "до конца приёма ответов" : "");
</script>

<div class="flex h-full flex-col gap-4 p-6">
  <header class="flex items-baseline justify-between gap-6">
    <div>
      <p class="text-lg uppercase tracking-wide text-muted">{cur.themeName}</p>
      {#if cur.special}
        <p class="text-sm text-gold">
          {cur.special === "auction" ? "аукцион" : "кот в мешке"} — в этой версии играется как обычный вопрос
        </p>
      {/if}
    </div>
    <p class="tv-price text-gold">{cur.price}</p>
  </header>

  <main class="flex flex-1 flex-col items-center justify-center gap-6 overflow-hidden text-center">
    {#each atoms as atom, i (i)}
      <Media {atom} />
    {/each}

    {#if revealing && cur.answers?.length}
      <div class="pop card border-good/50 bg-good/10 px-8 py-5">
        <p class="tv-question text-good">{cur.answers[0]}</p>
      </div>
    {/if}
  </main>

  <footer class="space-y-3">
    <p
      class="text-center text-2xl font-bold"
      class:text-gold={st.phase === "buzzOpen"}
      class:ring-live={st.phase === "buzzOpen"}
    >
      {status}
    </p>

    {#if st.phase === "voting" && cur.vote}
      <div class="flex items-center justify-center gap-8 text-2xl">
        <span class="text-muted">«{cur.answerText}»</span>
        <span class="text-good">за {cur.vote.for}</span>
        <span class="text-bad">против {cur.vote.against}</span>
        {#if cur.vote.pending?.length}
          <span class="text-muted">ждём {cur.vote.pending.length}</span>
        {/if}
      </div>
    {/if}

    <Timer remaining={game.remainingMs} progress={game.progress} label={timerLabel} />
  </footer>
</div>
