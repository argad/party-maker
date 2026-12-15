<script lang="ts">
  import type { AtomView } from "../lib/types";

  // Медиа приходит только экрану, поэтому этот компонент используется
  // исключительно там. На телефонах атомы с src просто не приезжают.
  let { atom, ondone, autoplay = true }: {
    atom: AtomView;
    ondone?: () => void;
    autoplay?: boolean;
  } = $props();
</script>

{#if atom.kind === "text"}
  <p class="tv-question">{atom.text}</p>
{:else if atom.kind === "image" && atom.src}
  <img
    src={atom.src}
    alt=""
    class="max-h-full max-w-full rounded-2xl object-contain"
  />
{:else if atom.kind === "video" && atom.src}
  <!-- svelte-ignore a11y_media_has_caption -->
  <video
    src={atom.src}
    {autoplay}
    controls={!!ondone}
    onended={ondone}
    onerror={ondone}
    playsinline
    class="max-h-full max-w-full rounded-2xl"
  ></video>
{:else if atom.kind === "audio" && atom.src}
  <!-- У звукового вопроса нет визуала: показываем, что идёт запись. -->
  <div class="flex flex-col items-center gap-6">
    <div class="ring-live flex h-32 w-32 items-center justify-center rounded-full bg-gold/20">
      <span class="text-6xl">♪</span>
    </div>
    <audio src={atom.src} {autoplay} controls onended={ondone} onerror={ondone} class="w-full max-w-md"></audio>
  </div>
{/if}
