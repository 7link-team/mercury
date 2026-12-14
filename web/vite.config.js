import { resolve } from "node:path";
import { defineConfig } from "vite";
import { releaseInfo } from "./release-info.mjs";

/**
 * Path addresses (docs/routing.md), as the gateway's nginx serves them: a page
 * request for /console… gets console.html, /help… gets help.html and any other
 * address gets index.html, the support page and workbench. Files, modules and
 * the paths proxied to the server are left alone. Used by `vite` and `vite preview`.
 */
export function historyFallback() {
  const rewrite = (request, _response, next) => {
    const url = request.url ?? "";
    const path = url.split("?")[0];
    const page = (request.method === "GET" || request.method === "HEAD") && (request.headers.accept ?? "").includes("text/html")
      && !path.split("/").pop().includes(".") && !/^\/(@|src\/|node_modules\/|v1\/|connection\/|docs(\/|$))/.test(path);
    if (page) request.url = (/^\/console(\/|$)/.test(path) ? "/console.html" : /^\/help(\/|$)/.test(path) ? "/help.html" : "/index.html") + url.slice(path.length);
    next();
  };
  return {
    name: "history-fallback",
    configureServer(server) { server.middlewares.use(rewrite); },
    configurePreviewServer(server) { server.middlewares.use(rewrite); },
  };
}

const target = process.env.IM_DEV_TARGET || "http://127.0.0.1:8080";
export default defineConfig(async () => ({
  plugins: [historyFallback()],
  // The release the built-in Help describes: IM_RELEASE_TAG or an exact git tag (release-info.mjs).
  define: { __HELP_RELEASE__: JSON.stringify(await releaseInfo()) },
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
}));
