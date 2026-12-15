<script lang="ts">
  import type { Game } from "../lib/game.svelte";
  import type { State, FinalView } from "../lib/types";
  import { theme } from "../lib/theme.svelte";
  import Buddy, { tint } from "../ui/Buddy.svelte";
  import Timer from "../ui/Timer.svelte";
  import Media from "../ui/Media.svelte";
  import MediaGroup from "./MediaGroup.svelte";

  let { game, st, final }: { game: Game; st: State; final: FinalView } = $props();

  const cur = $derived(st.current);
  const step = $derived(st.phase === "finalEliminate" ? 0 : st.phase === "finalBet" ? 1 :
    st.phase === "finalAnswer" ? 2 : 3);
  const active = $derived(st.players.find(p => p.id === (st.turnPlayerId ?? cur?.answererId)));
  const left = $derived(final.themes.filter(t => !t.removed));
  const size = $derived(cur?.scenario?.reduce((n, a) => n + (a.text?.length ?? 0), 0) ?? 0);
</script>

<div class="studio">
  <header class="flex flex-wrap items-center justify-between gap-3">
    <strong class="text-xl uppercase tracking-wider text-gold">{final.name}</strong>
    <ol class="flex gap-2 font-bold">
      {#each ["Темы", "Ставки", "Вопрос", "Ответы"] as title, i}
        <li class="rounded-full px-3 py-1" class:bg-ink-3={i === step}
          class:text-muted={i !== step} aria-current={i === step ? "step" : undefined}>
          {i < step ? "✓" : i + 1} {title}
        </li>
      {/each}
    </ol>
  </header>

  <main class="min-h-0 overflow-auto text-center">
    {#if step === 0}
      <h2 class="tv-title">Тему убирает <span class="text-gold">{active?.name}</span></h2>
      <div class="topics">
        {#each final.themes as topic, i}
          <div class="card topic" class:removed={topic.removed} style:--tint={tint(i)}>
            <span>{topic.removed ? "×" : String(i + 1).padStart(2, "0")}</span>
            <b>{topic.name}</b>
          </div>
        {/each}
      </div>
      <p class="hint">Осталось тем — {left.length}. Играем последнюю.</p>
    {:else if step === 1}
      <div class="ticket card pop">
        <p class="eyebrow">Тема финала</p>
        <h2>{left[0].name}</h2>
        <p class="hint">Сделайте тайную ставку на телефоне</p>
        <p class="text-muted">От 1 очка до всей суммы на вашем счёте</p>
      </div>
    {:else if step === 2}
      <p class="eyebrow">{cur?.themeName}</p>
      <div class="question-body" class:compact={size > 150 || (cur?.scenario?.length ?? 0) > 1}>
        {#each cur?.scenario ?? [] as atom}
          <Media {atom} />
        {/each}
      </div>
      <p class="hint">Запишите ответ на телефоне</p>
    {:else if cur}
      {#key cur.answererId}
        {#if !cur.verdict}
          <h2 class="tv-title">{active?.name}</h2>
          <p class="hint">{st.phase === "finalJudge" ? "Ведущий оценивает ответ" : "Проверяем ответ…"}</p>
        {:else}
          {@const win = cur.verdict === "correct"}
          <div class="result pop" class:verbose={(cur.answers?.[0]?.length ?? 0) > 125 || (cur.answerText?.length ?? 0) > 80}>
            <section class="card">
              <p class="eyebrow">{active?.name}</p>
              <h2>{cur.answerText ? "«" + cur.answerText + "»" : "Нет ответа"}</h2>
              <div class="tv-title" class:text-good={win} class:text-bad={!win}>
                {win ? "Верно · +" : "Неверно · −"}{cur.price}
              </div>
            </section>
            <section>
              <p class="eyebrow">Правильный ответ</p>
              <strong class="text-good">{cur.answers?.[0] ?? "Не указан в паке"}</strong>
              {#if cur.reveal}
                <MediaGroup {game} atoms={cur.reveal} playbackId={cur.playbackId} />
              {/if}
            </section>
          </div>
          {#if st.phase === "dispute"}
            <p class="hint">Игрок может оспорить решение</p>
          {:else if cur.vote}
            <p class="hint">Апелляция · за {cur.vote.for} из {cur.vote.needed} · против {cur.vote.against}</p>
          {/if}
        {/if}
      {/key}
    {/if}
  </main>

  <footer>
    <Timer remaining={game.remainingMs} progress={game.progress} />
    <ul class="roster" style:--columns={final.players.length > 5 ? Math.ceil(final.players.length / 2) : final.players.length}>
      {#each final.players as entry}
        {@const i = st.players.findIndex(p => p.id === entry.id)}
        {@const player = st.players[i]}
        {@const ready = step === 1 ? entry.betPlaced : step === 2 && entry.answered}
        <li class="card" class:active={active === player} style:--tint={tint(i)}>
          {#if theme.gang}<div class="avatar"><Buddy index={i} mood={entry.verdict ? entry.verdict === "correct" ? 1 : -1 : 0} /></div>{/if}
          <span class="truncate" class:opacity-50={!player.connected}>{player.name}</span>
          <b class="ml-auto tabular-nums">{player.score}</b>
          {#if ready || entry.verdict === "correct"}
            <span class="text-good">✓</span>
          {:else if entry.verdict}
            <span class="text-bad">×</span>
          {:else if step === 1 || step === 2}
            <span class="text-muted">…</span>
          {/if}
        </li>
      {/each}
    </ul>
  </footer>
</div>

<style>
  .studio {
    display: grid;
    grid-template-rows: auto minmax(0, 1fr) auto;
    gap: 1.5vh;
    height: 100%;
    padding: 1.8vh 3vw 2.4vh;
    overflow-wrap: anywhere;
    background: radial-gradient(ellipse at 50% 45%, color-mix(in srgb, var(--color-accent) 14%, transparent), transparent 70%);
  }
  main, section, .question-body {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: safe center;
    gap: 2vh;
  }
  main > * { flex: none; }
  .eyebrow { font-size: clamp(1rem, 2vw, 2.25rem); text-transform: uppercase; letter-spacing: .1em; font-weight: 850; }
  .hint { font-size: clamp(1rem, 1.8vw, 2rem); font-weight: 650; }
  .topics {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    width: min(94%, 84rem);
    gap: 1.5vh 1.6vw;
  }
  .topic {
    display: flex;
    align-items: center;
    padding: 1.3vh 1.2vw;
    gap: 1.4vw;
    text-align: left;
    font-size: clamp(1rem, min(2.2vw, 3.6vh), 2.6rem);
    line-height: 1.12;
    transition: opacity .25s;
  }
  .topic span {
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--tint);
    color: #19161c;
    font-size: .75em;
    font-weight: 900;
    width: 1.95em;
    height: 1.95em;
    flex: none;
  }
  .removed { opacity: .38; }
  .removed b { text-decoration: line-through; }
  .ticket { width: min(86%, 70rem); padding: 4vh 3vw; }
  .ticket h2 { font-size: clamp(2.25rem, min(6vw, 9vh), 6rem); font-weight: 950; margin: 3vh 0; line-height: 1.05; color: var(--color-gold); }
  .ticket .eyebrow { padding-bottom: 2vh; border-bottom: 2px dashed var(--color-line); }
  .question-body { max-width: 90%; }
  .question-body :global(.tv-question) { white-space: pre-line; font-size: min(4vw, 6vh); }
  .compact :global(.tv-question) { font-size: min(2.7vw, 4.2vh); }
  .question-body :global(:is(img, video)) { max-height: 48vh; }
  .compact :global(:is(img, video)) { max-height: 34vh; }
  .result { width: 96%; display: grid; grid-template-columns: 2fr 3fr; gap: 3vw; }
  .result section { padding: 2.5vh 1.5vw; min-width: 0; }
  .result h2, .result strong, .result :global(.tv-question) { font-size: clamp(1.2rem, min(2.65vw, 4vh), 3rem); line-height: 1.16; }
  .result :global(:is(img, video)) { max-height: 23vh; }
  .result.verbose :is(h2, strong) { font-size: clamp(1.05rem, min(2.2vw, 3.25vh), 2.5rem); }
  .result.verbose :global(:is(img, video)) { max-height: 19vh; }
  .roster {
    margin: 1.6vh auto 0;
    display: grid;
    grid-template-columns: repeat(var(--columns), minmax(0, 1fr));
    max-width: calc(26rem * var(--columns));
    gap: 1.3vh 1vw;
  }
  .roster li { display: flex; align-items: center; gap: .6vw; padding: .8vh 1vw; font-size: min(1.8vw, 3vh); font-weight: 750; }
  .avatar { width: 5vh; flex: none; }
  .roster .active { background: color-mix(in srgb, var(--tint) 25%, var(--color-ink-2)); border-color: var(--tint); }
  :global([data-theme="gang"]) .roster .active { background: var(--tint); border-color: var(--color-paper); }
</style>
