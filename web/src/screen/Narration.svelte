<script lang="ts">
  import type { Game } from "../lib/game.svelte";
  import type { Narration } from "../lib/types";

  let { game, config }: { game: Game; config: Narration } = $props();
  let example = $state<HTMLAudioElement>();
  let playing = $state(false);
  let failed = $state(false);

  function configure(voice: string, speed = config.speed) {
    if (voice !== config.voice) {
      example?.pause();
      failed = false;
    }
    game.send({ t: "narration", voice, speed });
  }

  $effect(() => {
    if (example) example.playbackRate = config.speed / 100;
  });

  function preview() {
    if (!example) return;
    if (playing) return example.pause();
    failed = false;
    example.currentTime = 0;
    example.playbackRate = config.speed / 100;
    void example.play().catch(() => (failed = true));
  }
</script>

<section class="card space-y-3 p-4">
  <label class="flex items-center justify-between gap-3">
    <span>
      <strong>Озвучивать вопросы</strong>
      <span class="block text-sm text-muted">Qwen3-TTS 1.7B · на этом компьютере</span>
    </span>
    <input type="checkbox" class="h-6 w-6 accent-[var(--color-accent)]"
      checked={!!config.voice} onchange={(e) => configure(e.currentTarget.checked ? "Ryan" : "")} />
  </label>

  {#if config.voice}
    <div class="flex flex-wrap items-center gap-3">
      <select aria-label="Голос" class="field" value={config.voice}
        onchange={(e) => configure(e.currentTarget.value)}>
        {#each ["Ryan", "Aiden", "Vivian", "Serena"] as voice}
          <option value={voice}>{voice}</option>
        {/each}
      </select>
      <select aria-label="Скорость речи" class="field" value={config.speed}
        onchange={(e) => configure(config.voice, Number(e.currentTarget.value))}>
        {#each [80, 90, 100, 110, 120, 130, 140] as speed}
          <option value={speed}>{speed / 100}×</option>
        {/each}
      </select>
      {#if config.preview}
        <audio bind:this={example} src={config.preview} preload="none"
          onplay={() => (playing = true)} onpause={() => (playing = false)}
          onerror={() => (failed = true)}></audio>
      {/if}
      <button class="btn-ghost" disabled={!config.preview} onclick={preview}>
        {playing ? "Остановить" : "Послушать пример"}
      </button>
    </div>
    {#if failed}<p class="text-bad">Не удалось воспроизвести пример</p>{/if}
    <div class="text-sm text-muted" aria-live="polite">
      {#if config.total < 0}
        Проверяем кеш…
      {:else if config.total === 0}
        В паке нет текстовых вопросов без аудио или видео.
      {:else}
        <div class="flex items-center gap-3">
          <progress class="h-2 flex-1 accent-[var(--color-accent)]" value={config.ready} max={config.total}></progress>
          <span>Готово {config.ready} из {config.total}</span>
        </div>
        {#if config.failed}
          <p class="text-bad">Без озвучки — {config.failed}. Для них останется таймер чтения.</p>
        {/if}
        {#if config.ready + config.failed < config.total}
          Можно начинать. Пока запись не готова, действует таймер чтения.
        {/if}
      {/if}
    </div>
  {/if}
</section>

<style>
  select.field { width: auto; }
</style>
