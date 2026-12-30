<script lang="ts">
  import { SvelteSet } from "svelte/reactivity";
  import type { Game } from "../lib/game.svelte";
  import type { AtomView } from "../lib/types";
  import Media from "../ui/Media.svelte";

  let { game, atoms, playbackId, question = false }: {
    game: Game;
    atoms: AtomView[];
    playbackId?: number;
    question?: boolean;
  } = $props();

  // В вопросе ждём только музыку, в ответе — также видео.
  function tracked(atom: AtomView) {
    if (!atom.src) return false;
    if (question) return atom.kind === "audio" && game.state?.settings.musicReadMs == null;
    return atom.kind === "audio" || atom.kind === "video";
  }

  const done = new SvelteSet<number>();
  const finished = $derived(atoms.every((atom, i) => !tracked(atom) || done.has(i)));

  // Если запись закончилась без связи, подтвердим её после переподключения.
  $effect(() => {
    if (playbackId && finished && game.live) {
      game.send({ t: "mediaDone", playbackId });
    }
  });
</script>

{#each atoms as atom, i (i)}
  {#if tracked(atom)}
    <Media {atom} autoplay={!!playbackId} ondone={() => done.add(i)} />
  {:else}
    <Media {atom} />
  {/if}
{/each}
