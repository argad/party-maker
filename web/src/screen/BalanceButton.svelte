<script lang="ts">
  import { theme } from "../lib/theme.svelte";
  import Buddy from "../ui/Buddy.svelte";
  import type { Game } from "../lib/game.svelte";
  import type { PlayerView } from "../lib/types";

  let { game, player, index, mood }: {
    game: Game; player: PlayerView; index?: number; mood?: number;
  } = $props();
  let dialog: HTMLDialogElement;
  let value = $state<number | undefined>();

  function edit() {
    value = player.score;
    dialog.showModal();
  }

  function save(event: SubmitEvent) {
    event.preventDefault();
    if (!Number.isSafeInteger(value)) return;
    game.send({ t: "setBalance", playerId: player.id, value });
    dialog.close();
  }
</script>

<button class="balance tap rounded-lg border px-2 text-sm" aria-label={"Изменить баланс: " + player.name}
  title={"Изменить баланс: " + player.name} onclick={edit}>
  {#if theme.gang && index !== undefined}
    <Buddy {index} {mood} />
  {:else}
    Баланс
  {/if}
</button>
<dialog bind:this={dialog} class="card m-auto p-5 text-paper backdrop:bg-black/60">
  <form class="grid gap-3" onsubmit={save}>
    <label class="grid gap-2">
      Баланс игрока {player.name}
      <input class="field" type="number" step="1" required bind:value />
    </label>
    <div class="flex gap-2">
      <button class="btn-gold px-3" disabled={!Number.isSafeInteger(value)}>Сохранить</button>
      <button class="btn-ghost px-3" type="button" onclick={() => dialog.close()}>Отмена</button>
    </div>
  </form>
</dialog>
