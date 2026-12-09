import { resolve } from "node:path";
import { defineConfig } from "vite";

const target = process.env.IM_DEV_TARGET || "http://127.0.0.1:8080";
export default defineConfig({
  server: {
    host: "127.0.0.1",
    strictPort: true,
    proxy: {
      "/v1": { target },
      "/connection": { target, ws: true },
      "/docs": { target },
      "^/openapi\\.(json|yaml)$": { target },
    },
  },
  build: {
    rollupOptions: {
      input: {
        main: resolve(import.meta.dirname, "index.html"),
        console: resolve(import.meta.dirname, "console.html"),
        help: resolve(import.meta.dirname, "help.html"),
      },
    },
  },
});
