<script lang="ts">
  import type { Game } from "../lib/game.svelte";

  let { game, src, speed, playbackId }: {
    game: Game;
    src: string;
    speed: number;
    playbackId: number;
  } = $props();

  let audio: HTMLAudioElement;
  let result = $state<"ended" | "failed">();
  const active = $derived(game.live && !game.state?.paused);

  // Повторные снапшоты не должны запускать вопрос заново.
  $effect(() => {
    if (!active) return;
    if (result) {
      game.send({ t: "mediaDone", playbackId, failed: result === "failed" });
      return;
    }
    const player = audio;
    let cancelled = false;
    player.playbackRate = speed / 100;
    void player.play().catch(() => {
      if (!cancelled) result = "failed";
    });
    return () => {
      cancelled = true;
      player.pause();
    };
  });
</script>

<audio bind:this={audio} {src} onended={() => (result = "ended")} onerror={() => (result = "failed")}></audio>
