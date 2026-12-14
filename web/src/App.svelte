<script lang="ts">
  import ThemePicker from "./ui/ThemePicker.svelte";
  import Home from "./screen/Home.svelte";
  import Screen from "./screen/Screen.svelte";
  import Phone from "./phone/Phone.svelte";

  // Роутер на три адреса — библиотека тут была бы тяжелее задачи.
  //   /          лендинг, создание комнаты
  //   /s/CODE    экран на телевизоре
  //   /r/CODE    телефон игрока или ведущего
  let path = $state(location.pathname);

  $effect(() => {
    const onPop = () => (path = location.pathname);
    addEventListener("popstate", onPop);
    return () => removeEventListener("popstate", onPop);
  });

  function go(next: string) {
    history.pushState({}, "", next);
    path = next;
  }

  const screenCode = $derived(match(path, "/s/"));
  const phoneCode = $derived(match(path, "/r/"));

  function match(p: string, prefix: string): string | null {
    if (!p.startsWith(prefix)) return null;
    const code = p.slice(prefix.length).replace(/\/+$/, "").toUpperCase();
    return /^[0-9A-Z]{4,10}$/.test(code) ? code : null;
  }
</script>

<ThemePicker />

{#if screenCode}
  <Screen code={screenCode} />
{:else if phoneCode}
  <Phone code={phoneCode} />
{:else}
  <Home onCreated={(code) => go(`/s/${code}`)} />
{/if}
