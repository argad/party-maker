<script lang="ts">
  import { theme, themes } from "../lib/theme.svelte";

  $effect(() => {
    document.documentElement.dataset.theme = theme.name;
    const background = getComputedStyle(document.documentElement).getPropertyValue("--color-ink").trim();
    document.querySelector('meta[name="theme-color"]')?.setAttribute("content", background);
  });
</script>

<div class="theme-bar">
  <label class="flex items-center gap-2 text-sm text-muted">
    Тема
    <select class="tap rounded-xl px-2 font-semibold text-paper focus-visible:outline-gold"
      value={theme.name} onchange={(e) => theme.select(e.currentTarget.value)}>
      {#each Object.entries(themes) as [key, label]}
        <option value={key}>{label}</option>
      {/each}
    </select>
  </label>
</div>

<style>
  .theme-bar {
    display: flex;
    justify-content: flex-end;
    padding-top: env(safe-area-inset-top);
    padding-right: max(1rem, env(safe-area-inset-right));
    background: var(--color-ink);
    box-shadow: inset 0 -1px var(--color-line);
  }

  option {
    background: var(--color-ink-2);
  }
</style>
