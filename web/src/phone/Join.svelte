<script lang="ts">
  import type { Role } from "../lib/types";

  let { code, onJoin }: { code: string; onJoin: (role: Role, name: string) => void } = $props();

  // Роль игрок выбирает сам, никаких проверок в MVP нет — так решено
  // в docs/product.md. Если ведущий игрой не предусмотрен, откажет сервер.
  let name = $state("");
  let role = $state<Role>("player");

  const ready = $derived(name.trim().length > 0);
</script>

<main class="safe flex min-h-dvh flex-col justify-center gap-8 p-6">
  <header class="text-center">
    <h1 class="text-3xl font-black text-gold">party maker</h1>
    <p class="text-muted">комната {code}</p>
  </header>

  <form
    class="space-y-5"
    onsubmit={(e) => {
      e.preventDefault();
      if (ready) onJoin(role, name.trim());
    }}
  >
    <label class="block space-y-2">
      <span class="text-sm text-muted">Как вас зовут</span>
      <input
        class="field text-lg"
        bind:value={name}
        maxlength="24"
        autocomplete="off"
        autocapitalize="words"
        placeholder="Имя"
      />
    </label>

    <div class="grid grid-cols-2 gap-3">
      <button
        type="button"
        class="tap rounded-2xl border p-4 text-center transition"
        class:border-accent={role === "player"}
        class:bg-accent={role === "player"}
        class:border-line={role !== "player"}
        onclick={() => (role = "player")}
      >
        <span class="block text-2xl">🎮</span>
        <span class="font-semibold">Играю</span>
      </button>

      <button
        type="button"
        class="tap rounded-2xl border p-4 text-center transition"
        class:border-accent={role === "host"}
        class:bg-accent={role === "host"}
        class:border-line={role !== "host"}
        onclick={() => (role = "host")}
      >
        <span class="block text-2xl">🎤</span>
        <span class="font-semibold">Веду</span>
      </button>
    </div>

    <button class="btn-gold w-full py-4 text-lg" type="submit" disabled={!ready}>
      Войти в комнату
    </button>
  </form>

  <p class="text-center text-sm text-muted">
    Вопросы и медиа смотрите на телевизоре — на телефоне только управление.
  </p>
</main>
