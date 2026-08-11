import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [svelte(), tailwindcss()],

  build: {
    // Собранный фронт вшивается в бинарник через go:embed, поэтому кладём
    // его прямо в пакет internal/web.
    outDir: "../internal/web/dist",
    // Не чистим папку: в ней лежит .gitkeep, без которого go:embed не найдёт
    // ни одного файла и сборка Go сломается на свежем клоне.
    emptyOutDir: false,
    target: "es2022",
  },

  // В разработке фронт живёт на своём порту, а API и сокет проксируются
  // в Go-сервер, поднятый рядом.
  server: {
    proxy: {
      "/api": "http://localhost:8080",
      "/media": "http://localhost:8080",
      "/ws": { target: "ws://localhost:8080", ws: true },
    },
  },
});
