<script lang="ts">
  import Timer from "../ui/Timer.svelte";
  import type { Game } from "../lib/game.svelte";
  import type { State } from "../lib/types";

  let { game, st }: { game: Game; st: State } = $props();

  const cur = $derived(st.current);

  // Ведущему текст вопроса нужен, чтобы зачитать, а правильный ответ —
  // чтобы судить. Медиа на телефон не приходит: если вопрос целиком
  // картинка или видео, ведущий смотрит на общий экран вместе со всеми.
  const questionText = $derived((cur?.scenario ?? []).map((a) => a.text).filter(Boolean).join("\n"));
  const answerer = $derived(st.players.find((p) => p.id === cur?.answererId));

  let editing = $state<string | null>(null);
  let draft = $state(0);

  function applyBalance(id: string) {
    if (Number.isFinite(draft)) game.send({ t: "setBalance", playerId: id, value: draft });
    editing = null;
  }
</script>

<div class="flex min-h-dvh flex-col">
  <header class="flex items-center justify-between border-b border-line px-4 py-3">
    <span class="text-sm text-muted">Ведущий</span>
    <span class="text-sm text-muted">{st.round?.name ?? ""}</span>
  </header>

  <main class="flex flex-1 flex-col gap-4 p-4">
    {#if st.paused}
      <p class="card p-6 text-center text-lg">Ждём, пока вернётся экран…</p>
    {:else if cur}
      <section class="card space-y-3 p-4">
        <p class="text-sm uppercase text-muted">{cur.themeName} · {cur.price}</p>
        {#if questionText}
          <p class="text-lg leading-snug">{questionText}</p>
        {:else}
          <p class="text-muted">Вопрос без текста — смотрите на экран</p>
        {/if}

        {#if cur.answers?.length}
          <div class="rounded-xl bg-good/10 p-3">
            <p class="text-xs uppercase text-muted">Правильный ответ</p>
            <p class="text-lg font-bold text-good">{cur.answers[0]}</p>
          </div>
        {/if}
      </section>

      {#if st.phase === "judging"}
        <section class="space-y-3">
          <p class="text-center text-lg">
            Отвечает <span class="font-bold text-gold">{answerer?.name ?? ""}</span>
          </p>
          <div class="grid grid-cols-2 gap-3">
            <button class="btn-good py-6 text-lg" onclick={() => game.send({ t: "judge", accept: true })}>
              Засчитать
            </button>
            <button class="btn-bad py-6 text-lg" onclick={() => game.send({ t: "judge", accept: false })}>
              Не засчитать
            </button>
          </div>
        </section>
      {/if}

      <Timer remaining={game.remainingMs} progress={game.progress} />
    {:else if st.phase === "lobby"}
      <p class="text-center text-lg text-muted">Ждём запуска игры с экрана</p>
    {:else if st.phase === "gameOver"}
      <p class="text-center text-2xl font-bold text-gold">Игра окончена</p>
    {:else}
      <p class="text-center text-lg text-muted">
        Ход выбирает {st.players.find((p) => p.id === st.turnPlayerId)?.name ?? "…"}
      </p>
    {/if}

    <section class="space-y-2">
      <h2 class="text-sm uppercase text-muted">Игроки</h2>
      {#each st.players as p (p.id)}
        <div class="card flex items-center gap-3 p-3">
          <span class="h-2 w-2 shrink-0 rounded-full" class:bg-good={p.connected} class:bg-muted={!p.connected}></span>
          <span class="flex-1 truncate font-semibold" class:text-gold={p.id === st.turnPlayerId}>
            {p.name}
          </span>

          {#if editing === p.id}
            <input
              class="field w-24 py-1 text-right"
              type="number"
              bind:value={draft}
              onkeydown={(e) => e.key === "Enter" && applyBalance(p.id)}
            />
            <button class="btn-ghost px-3 py-1" onclick={() => applyBalance(p.id)}>ОК</button>
          {:else}
            <button
              class="tap px-2 text-xl font-black tabular-nums"
              class:text-bad={p.score < 0}
              onclick={() => {
                editing = p.id;
                draft = p.score;
              }}
            >
              {p.score}
            </button>
            {#if st.phase === "pick" && p.connected}
              <button class="btn-ghost px-3 py-1 text-sm" onclick={() => game.send({ t: "setTurn", playerId: p.id })}>
                ход
              </button>
            {/if}
          {/if}
        </div>
      {/each}
      <p class="text-xs text-muted">Нажмите на баланс, чтобы поправить его вручную.</p>
    </section>
  </main>
</div>
