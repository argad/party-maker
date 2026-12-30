<script lang="ts">
  import { theme } from "../lib/theme.svelte";
  import Buddy, { tint } from "../ui/Buddy.svelte";
  import BalanceButton from "./BalanceButton.svelte";
  import Narration from "./Narration.svelte";
  import { primeAudio } from "../lib/audio";
  import type { Game } from "../lib/game.svelte";
  import type { State } from "../lib/types";

  let { game, st, code }: { game: Game; st: State; code: string } = $props();

  const joinUrl = $derived(sessionStorage.getItem(`pm:invite:${code}`));
  const needHost = $derived(st.settings.hasHost && !st.host?.connected);
  const canStart = $derived(st.players.length > 0 && !needHost);

  function start() {
    // Второй жест на вкладке: если первый почему-то не сработал, звук
    // всё равно будет разблокирован до первого медиавопроса.
    primeAudio();
    game.send({ t: "start" });
  }
</script>

<div class="lobby mx-auto grid h-full max-w-6xl items-center gap-8 overflow-y-auto p-6 lg:grid-cols-[auto_1fr]">
  <section class="card space-y-4 p-6 text-center">
    <img
      src="/api/rooms/{code}/qr.png"
      alt="QR-код для входа в комнату"
      class="mx-auto w-64 rounded-2xl bg-white p-3"
      width="256"
      height="256"
    />
    <p class="text-sm text-muted">Наведите камеру телефона</p>
    <p class="font-mono text-4xl font-black tracking-[0.2em] text-gold">{code}</p>
    {#if joinUrl}<p class="break-all text-sm text-muted">{joinUrl}</p>{/if}
  </section>

  <section class="space-y-6">
    <div>
      <h2 class="tv-title">{theme.gang ? "Собираем банду" : "Кто играет"}</h2>
      {#if st.pack}
        <p class="text-muted">
          {st.pack.name} · {st.pack.questions} вопросов{st.pack.hasFinal ? " + финал" : ""}
        </p>
      {/if}
    </div>

    {#if st.players.length === 0}
      {#if theme.gang}
        <div class="crew"><Buddy /><Buddy index={1} /><Buddy index={2} /></div>
      {/if}
      <p class="text-xl text-muted">Ждём первого игрока…</p>
    {:else}
      <ul class="grid gap-3 sm:grid-cols-2">
        {#each st.players as p, i (p.id)}
          <li class="card pop flex items-center gap-3 p-4" style:--tint={tint(i)}>
            {#if theme.gang}<span class="w-11 shrink-0"><Buddy index={i} /></span>{/if}
            <span class="h-3 w-3 rounded-full" class:bg-good={p.connected} class:bg-muted={!p.connected}></span>
            <span class="text-xl font-semibold">{p.name}</span>
            <BalanceButton {game} player={p} />
          </li>
        {/each}
      </ul>
    {/if}

    <p class="text-muted">
      {#if st.settings.hasHost}
        Ведущий: {st.host?.connected ? st.host.name : "ещё не подключился"}
      {:else}
        Без ведущего · проверка ответов автоматическая, апелляции решают игроки
      {/if}
    </p>

    {#if st.narration}
      <Narration {game} config={st.narration} />
    {/if}

    <button class="btn-gold px-10 py-5 text-2xl" onclick={start} disabled={!canStart}>
      Начать игру
    </button>

    {#if st.players.length >= 10}
      <p class="text-sm text-muted">Комната заполнена: больше десяти игроков не пустит.</p>
    {/if}
  </section>
</div>
