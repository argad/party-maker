<script module lang="ts">
  // Порядок участников в снимке сохраняется при переподключении.
  const colors = ["#ff795b", "#b39aff", "#62dbac", "#ff96c3", "#78cdff",
    "#ffab49", "#d0ec59", "#fc8de2", "#56dedb", "#ffa893"];

  export function tint(index: number) {
    return colors[index % colors.length] ?? colors[0];
  }

  const shapes = [
    "M50 3 60 17 76 9 77 26 94 27 86 43 98 54 83 63 87 81 69 80 62 96 48 85 34 95 29 78 11 80 16 62 2 52 16 42 7 26 25 25 27 8 41 17Z",
    "M7 56 Q5 28 24 29 Q28 5 49 15 Q73 3 79 30 Q108 44 87 66 Q88 89 63 84 Q43 100 30 81 Q5 86 7 56Z",
    "M23 15 71 8 Q87 6 89 25 L94 69 Q97 85 77 87 L30 93 Q14 94 12 74 L7 32 Q5 17 23 15Z",
    "M50 91 Q-10 50 14 22 Q32 3 50 27 Q78 1 91 29 Q104 54 50 91Z",
    "M7 60 Q10 26 26 9 L42 23 Q54 19 63 23 L81 8 Q111 87 56 91 Q13 94 7 60Z",
    "M37 9 Q50 1 62 10 L94 67 Q102 87 82 90 L18 90 Q-1 88 7 68Z",
    "M7 55 Q4 27 29 23 Q30 2 48 11 Q73 1 71 24 Q98 29 92 55 L92 90 71 80 50 93 29 80 8 90Z",
    "M13 40 Q-3 6 20 9 Q30 10 34 25 Q52 15 67 25 Q83 -4 95 18 Q99 32 86 40 C115 111 -12 111 13 40Z",
    "M50 4 64 26 93 18 82 47 97 66 70 70 62 95 44 80 17 91 22 64 3 47 27 36Z",
    "M50 4 C90 28 117 88 52 94 C-10 98 3 37 50 4Z",
  ];
</script>

<script lang="ts">
  let { index = 0, mood = 0, eyes = false }: {
    index?: number; mood?: number; eyes?: boolean;
  } = $props();
</script>

<svg class="buddy" viewBox={eyes ? "23 23 54 40" : "0 0 100 100"} aria-hidden="true"
  stroke="#19161c" stroke-width="3.3" stroke-linejoin="round" stroke-linecap="round"
  class:happy={mood > 0} class:sad={mood < 0}>
  {#if !eyes}
    <path d={shapes[index] ?? shapes[0]} fill={tint(index)} />
  {/if}
  <g transform="rotate({index % 2 ? -7 : 6} 50 43)">
    <g class="blink" style:animation-delay={-index * 0.63 + "s"}>
      {#each [40, 60] as x}
        <ellipse cx={x} cy="43" rx="10" ry="15" fill="#fffcf6" />
        <ellipse cx={x + (index % 2 ? -3 : 3)} cy={mood < 0 ? 49 : 45} rx="4" ry="8" fill="#19161c" />
      {/each}
    </g>
    {#if !eyes}
      {#if mood < 0}
        <path d="M39 71 Q49 60 61 71" fill="none" />
      {:else if mood > 0 || index % 2 === 0}
        <path d={mood > 0 ? "M32 60 Q50 66 68 60 Q52 97 32 60Z" : "M37 61 Q48 85 64 59Z"} fill="#19161c" />
        {#if mood > 0}<path d="M44 74 Q50 70 55 74" stroke="#ff8996" />{/if}
      {:else}
        <path d="M38 63 Q50 76 62 61" fill="none" />
      {/if}
    {/if}
  </g>
</svg>

<style>
  .buddy { width: 100%; flex: none; display: block; }
  @media (prefers-reduced-motion: no-preference) {
    .blink { transform-origin: 50px 43px; animation: blink 5s infinite; }
    .happy { animation: jump .44s ease-out 2; }
    .sad { animation: shake .32s ease-out 2; }
  }
  @keyframes blink { 91%, 97% { transform: scaleY(1); } 94% { transform: scaleY(.06); } }
  @keyframes jump { 45% { transform: translateY(-18%) rotate(9deg); } }
  @keyframes shake { 25% { transform: rotate(-12deg); } 75% { transform: rotate(12deg); } }
</style>
