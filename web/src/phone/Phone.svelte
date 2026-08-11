<script lang="ts">
  import Join from "./Join.svelte";
  import Session from "./Session.svelte";
  import type { Role } from "../lib/types";

  let { code }: { code: string } = $props();

  interface Identity {
    role: Role;
    name: string;
  }

  // Если в этом браузере уже есть токен для комнаты, спрашивать имя заново
  // незачем: сервер вернёт человека на его место с прежним балансом.
  function remembered(): Identity | null {
    for (const role of ["player", "host"] as Role[]) {
      try {
        if (localStorage.getItem(`pm:${role}:${code}`)) return { role, name: "" };
      } catch {
        return null;
      }
    }
    return null;
  }

  let identity = $state<Identity | null>(remembered());
</script>

{#if identity}
  {#key `${identity.role}:${identity.name}`}
    <Session
      {code}
      role={identity.role}
      name={identity.name}
      onLeave={() => (identity = null)}
    />
  {/key}
{:else}
  <Join {code} onJoin={(role, name) => (identity = { role, name })} />
{/if}
