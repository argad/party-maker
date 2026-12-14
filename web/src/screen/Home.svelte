<script lang="ts">
  import { theme } from "../lib/theme.svelte";
  import Buddy from "../ui/Buddy.svelte";
  import { createRoom } from "../lib/api";
  import { primeAudio } from "../lib/audio";

  let { onCreated }: { onCreated: (code: string) => void } = $props();

  let busy = $state(false);
  let error = $state<string | null>(null);

  async function create() {
    // Единственный надёжный момент разблокировать звук — реальный клик.
    primeAudio();

    busy = true;
    error = null;
    try {
      const room = await createRoom();
      // Тем же ключом пользуется Game при role="screen".
      sessionStorage.setItem(`pm:invite:${room.code}`, room.joinUrl);
      localStorage.setItem(`pm:screen:${room.code}`, room.ownerToken);
      onCreated(room.code);
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<main class="home safe flex min-h-(--page-height) flex-col items-center justify-center gap-10 p-6 text-center">
  <div class="space-y-3">
    <h1 class="tv-title text-gold">
      {#if theme.gang}
        <span class="star"><Buddy /></span>
        <span class="block">party</span> maker
        <span class="cloud"><Buddy index={1} /></span>
      {:else}
        party maker
      {/if}
    </h1>
    <p class="max-w-xl text-lg text-muted">
      {#if theme.gang}
        Вопросы на ТВ. Кнопки на телефонах.
      {:else}
        Своя игра для компании перед телевизором. Этот экран — телевизор,
        играют с телефонов по QR-коду.
      {/if}
    </p>
  </div>

  <button class="start-button btn-gold px-10 py-5 text-2xl" onclick={create} disabled={busy}>
    {busy ? "Создаём…" : "Создать комнату"}
  </button>

  {#if error}
    <p class="text-bad">{error}</p>
  {/if}

  <p class="max-w-md text-sm text-muted">
    {#if theme.gang}
      Загрузите пак .siq и пригласите до 10 игроков по QR-коду.
      Оставьте эту вкладку открытой до конца игры.
    {:else}
      Открывайте эту страницу на том устройстве, которое подключено к телевизору:
      комната живёт, пока жива эта вкладка.
    {/if}
  </p>
</main>
