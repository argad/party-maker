<script lang="ts">
  import { theme } from "../lib/theme.svelte";
  import Buddy from "../ui/Buddy.svelte";
  import { uploadPack, type PackReport } from "../lib/api";
  import type { Game } from "../lib/game.svelte";
  import { defaultSettings, type Settings } from "../lib/types";

  let { game, code }: { game: Game; code: string } = $props();

  // Настройки задаются здесь и на всю игру фиксируются — так решено
  // в docs/product.md.
  let s = $state<Settings>(defaultSettings());
  let sent = $state(false);

  let file = $state<File | null>(null);
  let progress = $state(0);
  let uploading = $state(false);
  let report = $state<PackReport | null>(null);
  let error = $state<string | null>(null);
  let dragging = $state(false);

  // Секунды в интерфейсе, миллисекунды в протоколе.
  function push() {
    game.send({ t: "settings", settings: $state.snapshot(s) });
    sent = true;
    setTimeout(() => (sent = false), 1200);
  }

  function choose(list: FileList | null) {
    const f = list?.[0];
    if (!f) return;
    file = f;
    error = null;
    report = null;
  }

  async function send() {
    if (!file) return;
    push();
    uploading = true;
    progress = 0;
    error = null;
    try {
      report = await uploadPack(code, file, (p) => (progress = p));
    } catch (e) {
      error = (e as Error).message;
    } finally {
      uploading = false;
    }
  }

  const mb = (bytes: number) => (bytes / 1024 / 1024).toFixed(1);
</script>

<div class="setup mx-auto grid max-w-5xl gap-6 p-6 lg:grid-cols-2">
  <section class="card space-y-5 p-6">
    <h2 class="text-xl font-bold">Настройки игры</h2>

    <label class="flex items-center justify-between gap-4">
      <span>Ведущий</span>
      <input type="checkbox" class="h-6 w-6 accent-[var(--color-accent)]" bind:checked={s.hasHost} />
    </label>

    {#if !s.hasHost}
      <label class="flex items-center justify-between gap-4">
        <span>Засчитывать половину очков за только название песни или только за автора</span>
        <input type="checkbox" class="h-6 w-6 accent-[var(--color-accent)]" bind:checked={s.musicHalfCredit} />
      </label>
    {/if}

    <label class="flex items-center justify-between gap-4">
      <span>Первый ход</span>
      <select class="field w-48" bind:value={s.firstTurn} disabled={!s.hasHost}>
        <option value="random">жребий</option>
        <option value="host">назначает ведущий</option>
      </select>
    </label>

    {#each [{ key: "readMs", label: "Чтение вопроса" }, { key: "buzzMs", label: "Кнопка открыта" }, { key: "answerMs", label: "Ответ" }, { key: "appealMs", label: "Апелляция" }, { key: "voteMs", label: "Голосование" }] as row (row.key)}
      <label class="flex items-center justify-between gap-4">
        <span>{row.label}</span>
        <span class="flex items-center gap-2">
          <input
            type="number"
            min="0"
            max="300"
            class="field w-24 text-right"
            value={Math.round(s[row.key as "readMs"] / 1000)}
            oninput={(e) => {
              const v = Number((e.currentTarget as HTMLInputElement).value) * 1000;
              s = { ...s, [row.key]: Number.isFinite(v) ? v : 0 };
            }}
          />
          <span class="text-muted">с</span>
        </span>
      </label>
    {/each}

    <label class="flex items-center justify-between gap-4">
      <span>Музыкальный вопрос до открытия кнопки</span>
      <select class="field w-48" bind:value={s.musicReadMs}>
        <option value={undefined}>До конца трека</option>
        {#each [0, 5, 10, 15, 20, 30, 45, 60, 90, 120] as seconds}
          <option value={seconds * 1000}>{seconds} с</option>
        {/each}
      </select>
    </label>

    <p class="text-sm text-muted">
      Время чтения отсчитывается с показа вопроса. При нуле нажимать можно сразу.
      Для вопросов с аудио действует отдельная настройка.
    </p>
    <p class="text-sm text-muted">
      «Апелляция» — сколько есть у ответившего, чтобы нажать «Оспорить»,
      а «голосование» — сколько остальные решают, согласны ли они.
    </p>

    <button class="btn-ghost w-full" onclick={push}>
      {sent ? "Сохранено" : "Применить настройки"}
    </button>
  </section>

  <section class="card space-y-5 p-6">
    <h2 class="text-xl font-bold">Пак вопросов</h2>

    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <label
      class="flex cursor-pointer flex-col items-center justify-center gap-3 rounded-2xl border-2 border-dashed p-10 text-center transition"
      class:border-accent={dragging}
      class:border-line={!dragging}
      ondragover={(e) => {
        e.preventDefault();
        dragging = true;
      }}
      ondragleave={() => (dragging = false)}
      ondrop={(e) => {
        e.preventDefault();
        dragging = false;
        choose(e.dataTransfer?.files ?? null);
      }}
    >
      <input
        type="file"
        accept=".siq"
        class="hidden"
        onchange={(e) => choose((e.currentTarget as HTMLInputElement).files)}
      />
      {#if theme.gang}
        <span class="w-24"><Buddy index={2} /></span>
      {:else}
        <span class="text-4xl">📦</span>
      {/if}
      {#if file}
        <span class="font-semibold">{file.name}</span>
        <span class="text-sm text-muted">{mb(file.size)} МБ</span>
      {:else}
        <span class="font-semibold">Перетащите .siq или нажмите</span>
        <span class="text-sm text-muted">Формат SIGame, вместе с медиа</span>
      {/if}
    </label>

    {#if uploading}
      <div class="space-y-2">
        <div class="h-2 overflow-hidden rounded-full bg-ink-3">
          <div class="h-full bg-accent transition-[width]" style="width: {progress * 100}%"></div>
        </div>
        <p class="text-sm text-muted">
          {progress < 1 ? `Загрузка ${Math.round(progress * 100)}%` : "Разбираем пак…"}
        </p>
      </div>
    {/if}

    {#if error}
      <p class="rounded-xl bg-bad/15 p-3 text-bad">{error}</p>
    {/if}

    {#if report}
      <div class="space-y-1 rounded-xl bg-good/10 p-4">
        <p class="font-semibold">{report.name}</p>
        <p class="text-sm text-muted">
          {report.rounds} раунда · {report.themes} тем · {report.questions} вопросов{report.hasFinal ? " + финал" : ""} · {report.media} файлов
        </p>
        {#if report.warnings?.length}
          <details class="pt-2 text-sm text-muted">
            <summary class="cursor-pointer">Предупреждений: {report.warnings.length}</summary>
            <ul class="list-disc space-y-1 py-2 pl-5">
              {#each report.warnings as w (w)}<li>{w}</li>{/each}
            </ul>
          </details>
        {/if}
      </div>
    {/if}

    <button class="btn-gold w-full" onclick={send} disabled={!file || uploading}>
      Загрузить пак
    </button>

    <p class="text-sm text-muted">
      Финальный раунд не играется, аукцион и кот в мешке идут как обычные
      вопросы.
    </p>
  </section>
</div>
