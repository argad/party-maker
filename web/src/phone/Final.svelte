<script lang="ts">
  import type { Game } from "../lib/game.svelte";
  import type { State, FinalView } from "../lib/types";
  import Timer from "../ui/Timer.svelte";
  import { tint } from "../ui/Buddy.svelte";

  let { game, st, final }: { game: Game; st: State; final: FinalView } = $props();

  let bet = $state<number>();
  let answer = $state("");
  const id = $derived(game.self?.playerId);
  const host = $derived(game.self?.role === "host");
  const player = $derived(st.players.find(p => p.id === id));
  const me = $derived(final.players.find(p => p.id === id));
  const max = $derived(player?.score ?? 0);
  const cur = $derived(st.current);
  const active = $derived(st.players.find(p => p.id === (st.turnPlayerId ?? cur?.answererId)));
  const myTurn = $derived(!!me && id === st.turnPlayerId);
  const topic = $derived(final.themes.find(t => !t.removed)?.name);
  const question = $derived(cur?.scenario?.map(a => a.text).join("\n"));
  const valid = $derived(bet !== undefined && Number.isInteger(bet) && bet >= 1 && bet <= max);
</script>

<div class="mx-auto flex min-h-(--page-height) max-w-lg flex-col">
  <header class="flex items-center justify-between gap-2 px-5 py-3">
    <strong class="truncate">{host ? "Ведущий" : player?.name}</strong>
    <span class="shrink-0 font-black tabular-nums">{host ? "Финал" : max + " очк."}</span>
  </header>
  <main class="flex flex-1 flex-col gap-4 p-4">
    {#if st.paused || !game.live}
      <p class="card p-6 text-center">Ждём восстановления связи…</p>
    {:else}
      <Timer remaining={game.remainingMs} progress={game.progress} />
      {#if !host && !me}
        <p class="rounded-xl bg-ink-3 p-3 text-center">Вы зритель. В финал проходят со счётом выше нуля.</p>
      {/if}
      {#if st.phase === "finalEliminate"}
        <h2>{myTurn ? "Уберите одну тему" : "Тему убирает " + active?.name}</h2>
        <div class="choices grid gap-3">
          {#each final.themes as topic, i}
            <button class="tap flex items-center gap-3 rounded-2xl bg-ink-2 px-4 py-2 text-left font-bold"
              class:line-through={topic.removed} class:removed={topic.removed}
              disabled={!myTurn || topic.removed}
              onclick={() => game.send({ t: "eliminate", themeIdx: i })}>
              <span class="grid size-8 shrink-0 place-items-center rounded-full text-black" style:background={tint(i)}>
                {topic.removed ? "×" : i + 1}
              </span>
              {topic.name}
            </button>
          {/each}
        </div>
      {:else if st.phase === "finalBet"}
        <p class="label">Тема финала</p>
        <h2>{topic}</h2>
        {#if me && !me.betPlaced}
          <form class="card space-y-4 p-5" onsubmit={e => {
            e.preventDefault();
            if (valid) game.send({ t: "bet", value: bet });
          }}>
            <label for="bet" class="block text-center font-semibold">Тайная ставка от 1 до {max}</label>
            <input id="bet" class="field text-center text-4xl font-black tabular-nums"
              type="number" inputmode="numeric" min="1" max={max} required bind:value={bet} placeholder="0" />
            <div class="flex gap-2">
              <button type="button" class="btn-ghost flex-1" onclick={() => bet = Math.max(1, Math.floor(max / 2))}>Половина</button>
              <button type="button" class="btn-ghost flex-1" onclick={() => bet = max}>Ва-банк</button>
            </div>
            <button class="btn-gold w-full py-4 text-lg" disabled={!valid}>Сделать ставку</button>
          </form>
          <p class="text-center text-muted">За верный ответ прибавим ставку, за ошибку или пропуск вычтем. Если время истечёт, ставка составит 1 очко.</p>
        {:else}
          <h2 class="my-auto">{me ? "Ставка принята · " + me.bet : "Финалисты делают ставки"}</h2>
          <p class="label">Готовы {final.players.filter(p => p.betPlaced).length} из {final.players.length}</p>
        {/if}
      {:else if cur}
        {#if st.phase === "finalAnswer"}
          <p class="label">Финал · {topic}</p>
          <p class="card whitespace-pre-line p-4 text-lg leading-snug">{question || "Вопрос на экране телевизора"}</p>
          {#if me && !me.answered}
            <form class="space-y-3" onsubmit={e => {
              e.preventDefault();
              if (answer.trim()) game.send({ t: "answer", text: answer.trim() });
            }}>
              <label for="answer" class="block font-bold">Ваш ответ · на кону {me.bet}</label>
              <input id="answer" class="field text-xl" maxlength="200" autocomplete="off" required bind:value={answer} />
              <button class="btn-gold w-full py-4 text-lg" disabled={!answer.trim()}>Отправить ответ</button>
            </form>
          {:else}
            <h2>{me ? "Ответ принят" : "Финалисты пишут ответы"}</h2>
            {#if me}<p class="text-center">«{me.answer}» · ставка {me.bet}</p>{/if}
          {/if}
          {#if host}<p class="text-good">Правильный ответ — {cur.answers?.[0]}</p>{/if}
        {:else if (st.phase === "finalJudge" && !host) || st.phase === "checking"}
          <h2 class="my-auto">Идёт проверка ответа · {active?.name}</h2>
        {:else}
          <section class="card space-y-3 p-5 text-center">
            <p class="label">{active?.name}</p>
            <h2>{cur.answerText ? "«" + cur.answerText + "»" : "Нет ответа"}</h2>
            {#if cur.verdict}
              {@const win = cur.verdict === "correct"}
              <p class="text-2xl font-black" class:text-good={win} class:text-bad={!win}>
                {win ? "Верно · +" : "Неверно · −"}{cur.price}
              </p>
            {/if}
          </section>
          <div class="text-center">
            <p class="label">Правильный ответ</p>
            <p class="text-xl font-bold text-good">{cur.answers?.join(" / ") || "Не указан в паке"}</p>
          </div>
          {#if host && st.phase === "finalJudge"}
            <div class="grid grid-cols-2 gap-3">
              {#each [true, false] as accept}
                <button class:btn-good={accept} class:btn-bad={!accept}
                  onclick={() => game.send({ t: "judge", playerId: cur?.answererId, accept })}>
                  {accept ? "Засчитать" : "Не засчитать"}
                </button>
              {/each}
            </div>
          {:else if id && cur.appealEligible?.includes(id)}
            <button class="btn-ghost" onclick={() => game.send({ t: "dispute" })}>Оспорить</button>
          {:else if cur.vote}
            <p class="text-center font-semibold">Апелляция · за {cur.vote.for} из {cur.vote.needed}</p>
            {#if id && cur.vote.pending?.includes(id)}
              <div class="grid grid-cols-2 gap-3">
                <button class="btn-good" onclick={() => game.send({ t: "vote", accept: true })}>Засчитать</button>
                <button class="btn-bad" onclick={() => game.send({ t: "vote", accept: false })}>Не засчитать</button>
              </div>
            {/if}
          {/if}
        {/if}
      {/if}
    {/if}
  </main>
</div>

<style>
  main { overflow-wrap: anywhere; }
  h2 { font-size: 1.65rem; line-height: 1.12; font-weight: 900; text-align: center; }
  .label { font-size: .85rem; text-align: center; color: var(--color-muted); letter-spacing: .08em; text-transform: uppercase; font-weight: 750; }
  button.removed:disabled { opacity: .35; }
  @media (max-height: 820px) {
    .choices { gap: .55rem; }
    .choices button { padding-block: .2rem; }
  }
</style>
