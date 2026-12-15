<script lang="ts">
  import { theme as design } from "../lib/theme.svelte";
  import Buddy, { tint } from "../ui/Buddy.svelte";
  import Timer from "../ui/Timer.svelte";
  import type { Game } from "../lib/game.svelte";
  import type { State } from "../lib/types";

  let { game, st, me }: { game: Game; st: State; me: string } = $props();

  let answer = $state("");

  const cur = $derived(st.current);
  const myTurn = $derived(st.turnPlayerId === me);
  const iAnswer = $derived(cur?.answererId === me);
  const iPassed = $derived(cur?.passed?.includes(me) ?? false);
  const iAmOut = $derived(iPassed || cur?.wrong?.includes(me));
  const iVoted = $derived(!(cur?.vote?.pending?.includes(me) ?? false));
  const index = $derived(st.players.findIndex((p) => p.id === me));
  const player = $derived(st.players[index]);
  const myScore = $derived(player?.score ?? 0);
  // Кто может судить апелляцию: все подключённые, кроме самого отвечавшего.
  const judges = $derived(st.players.filter((p) => p.id !== me && p.connected).length);

  // Текст вопроса на телефон приходит, медиа — нет: его показывает телевизор.
  const questionText = $derived((cur?.scenario ?? []).map((a) => a.text).filter(Boolean).join("\n"));

  function buzz() {
    navigator.vibrate?.(30);
    game.send({ t: "buzz", clientTs: Date.now() });
  }

  function submit() {
    const text = answer.trim();
    if (!text) return;
    game.send({ t: "answer", text });
    answer = "";
  }
</script>

<div class="flex min-h-(--page-height) flex-col" class:buzzing={st.phase === "buzzOpen" && !st.paused}>
  <header class="flex items-center justify-between border-b border-line px-4 py-3">
    {#if design.gang && player}
      <span class="identity"><Buddy {index} /><span class="truncate">{player.name}</span></span>
    {:else}
      <span class="text-sm text-muted">{st.round?.name ?? "party maker"}</span>
    {/if}
    <span class="text-xl font-black tabular-nums" class:text-bad={myScore < 0}>{myScore}</span>
  </header>

  <main class="flex flex-1 flex-col gap-4 p-4">
    {#if st.paused}
      <p class="card p-6 text-center text-lg">Ждём, пока вернётся экран…</p>
    {:else if st.phase === "lobby"}
      <div class="flex flex-1 flex-col items-center justify-center gap-3 text-center">
        {#if design.gang}<div class="w-40"><Buddy {index} /></div>{/if}
        <p class="text-xl">Вы в игре</p>
        <p class="text-muted">Ждём, пока экран запустит партию</p>
        <p class="text-muted">Игроков: {st.players.length}</p>
      </div>
    {:else if st.phase === "pick"}
      {#if myTurn}
        <p class="text-center text-lg font-semibold text-gold">Ваш ход — выбирайте вопрос</p>
        <div class="space-y-3">
          {#each st.round?.themes ?? [] as theme, ti (ti)}
            <div class="pick-row space-y-2" style:--tint={tint(ti)}>
              <p class="text-sm font-bold uppercase text-muted">{theme.name}</p>
              <div class="flex flex-wrap gap-2">
                {#each theme.questions as cell, qi (qi)}
                  <button
                    class="tap min-w-20 flex-1 rounded-xl px-3 py-3 text-lg font-bold tabular-nums transition"
                    class:bg-ink-3={cell.taken}
                    class:text-muted={cell.taken}
                    class:bg-gold={!cell.taken}
                    class:text-ink={!cell.taken}
                    disabled={cell.taken}
                    onclick={() => game.send({ t: "pick", themeIdx: ti, questionIdx: qi })}
                  >
                    {cell.taken ? "—" : cell.price}
                  </button>
                {/each}
              </div>
            </div>
          {/each}
        </div>
      {:else}
        <div class="flex flex-1 flex-col items-center justify-center gap-2 text-center">
          <p class="text-muted">Выбирает вопрос</p>
          <p class="text-2xl font-bold">
            {st.players.find((p) => p.id === st.turnPlayerId)?.name ?? "…"}
          </p>
        </div>
      {/if}
    {:else if st.phase === "reveal" || st.phase === "dispute"}
      <div class="flex flex-1 flex-col items-center justify-center gap-3 text-center">
        <!-- Вердикт называется прямо: раньше здесь был только правильный
             ответ зелёным, и после неверной попытки это читалось как
             «вам засчитано». -->
        {#if design.gang}
          {@const mood = iAnswer && cur?.verdict ? (cur.verdict === "wrong" ? -1 : 1) : 0}
          <div class="w-32"><Buddy {index} {mood} /></div>
        {/if}
        {#if cur?.verdict === "correct"}
          <p class="text-xl font-bold text-good">Ответ засчитан</p>
        {:else if cur?.verdict === "half"}
          <p class="text-xl font-bold text-good">Засчитана половина очков</p>
        {:else if cur?.verdict === "wrong"}
          <p class="text-xl font-bold text-bad">Ответ не засчитан</p>
          {#if cur?.answerText}
            <p class="text-muted">
              {iAnswer ? "вы ответили" : "ответ был"} «{cur.answerText}»
            </p>
          {/if}
        {/if}
        <p class="text-muted">Правильный ответ</p>
        <p class="text-2xl font-bold text-good">{cur?.answers?.[0] ?? ""}</p>
        {#if st.phase === "dispute"}
          {#if cur?.appealEligible?.includes(me)}
            <button class="btn-ghost w-full py-5 text-lg" onclick={() => game.send({ t: "dispute" })}>Оспорить</button>
            {#if judges === 0}<p class="text-muted">Судить апелляцию некому</p>{/if}
          {/if}
          <Timer remaining={game.remainingMs} progress={game.progress} />
        {/if}
      </div>
    {:else if st.phase === "gameOver"}
      <div class="flex flex-1 flex-col items-center justify-center gap-3 text-center">
        {#if design.gang}<div class="w-40"><Buddy {index} mood={st.winnerIds?.includes(me) ? 1 : 0} /></div>{/if}
        <p class="text-3xl font-black text-gold">
          {st.winnerIds?.includes(me) ? "Победа!" : "Игра окончена"}
        </p>
        <p class="text-xl">Ваш результат: {myScore}</p>
        {#if st.pack?.hasFinal && !st.final}<p>Никто не вышел в финал</p>{/if}
      </div>
    {:else if st.phase === "roundOver"}
      <p class="my-auto text-center text-2xl font-bold">Дальше — {st.nextRoundName}</p>
    {:else if cur}
      <div class="prompt space-y-2">
        <p class="text-sm uppercase text-muted">{cur.themeName} · {cur.price}</p>
        {#if questionText}
          <p class="text-lg leading-snug">{questionText}</p>
        {:else}
          <p class="text-muted">Вопрос на экране телевизора</p>
        {/if}
      </div>

      <div class="flex-1"></div>

      {#if st.phase === "checking"}
        <p>Проверяем ответ…</p>
      {:else if st.phase === "voting" && !iAnswer}
        <div class="space-y-3">
          <p class="text-center text-muted">
            {st.players.find((p) => p.id === cur.answererId)?.name ?? ""} оспаривает
          </p>
          {#if cur.answerText}<p class="card p-4 text-center text-xl">«{cur.answerText}»</p>{/if}
          <p class="text-center text-muted">
            Правильный ответ:
            <span class="font-semibold text-good">{cur.answers?.[0] ?? ""}</span>
          </p>
          {#if iVoted}
            <p class="text-center text-muted">Голос принят, ждём остальных</p>
          {:else}
            <div class="grid grid-cols-2 gap-3">
              <button class="btn-good py-5 text-lg" onclick={() => game.send({ t: "vote", accept: true })}>
                Согласен
              </button>
              <button class="btn-bad py-5 text-lg" onclick={() => game.send({ t: "vote", accept: false })}>
                Не согласен
              </button>
            </div>
          {/if}
        </div>
      {:else if st.phase === "answering" && iAnswer}
        <form
          class="space-y-3"
          onsubmit={(e) => {
            e.preventDefault();
            submit();
          }}
        >
          <p class="text-center font-semibold text-gold">Ваш ответ</p>
          <!-- svelte-ignore a11y_autofocus -->
          <input class="field text-lg" bind:value={answer} maxlength="200" autofocus />
          <button class="btn-gold w-full py-4 text-lg" type="submit" disabled={!answer.trim()}>
            Ответить
          </button>
        </form>
      {:else if st.phase === "buzzOpen"}
        <button
          class="buzzer tap w-full rounded-3xl bg-gold py-12 text-3xl font-black text-ink disabled:bg-ink-3 disabled:text-muted"
          class:ring-live={!iAmOut}
          disabled={iAmOut}
          onclick={buzz}
        >
          {#if design.gang && !iAmOut}<Buddy eyes />{/if}
          {iPassed ? "Вы сказали пас" : iAmOut ? "Вы уже отвечали" : design.gang ? "Ответить" : "ОТВЕТИТЬ"}
        </button>
        {#if !iAmOut}
          <button class="pass btn-ghost w-full" onclick={() => game.send({ t: "pass" })}>Пас</button>
        {/if}
      {:else}
        <p class="text-center text-lg text-muted">
          {#if iAnswer && st.phase === "voting"}
            Апелляция на голосовании: за {cur.vote?.for ?? 0} из {cur.vote?.needed ?? 0} нужных
          {:else if iAnswer}
            Отвечайте вслух — ведущий слушает
          {:else if cur.answererId}
            Отвечает {st.players.find((p) => p.id === cur.answererId)?.name ?? ""}
          {:else}
            Слушайте вопрос
          {/if}
        </p>
      {/if}

      <Timer remaining={game.remainingMs} progress={game.progress} />
    {/if}
  </main>
</div>
