import { defineConfig } from "vite";
import en from "./src/help/en-US";
import ms from "./src/help/ms-MY";
import zh from "./src/help/zh-CN";

export default defineConfig({
  build: {
    outDir: "../.tmp/help-pages",
    emptyOutDir: true,
    rollupOptions: { input: "help.html" },
  },
  plugins: [{
    name: "help-pages-entries",
    generateBundle: {
      order: "post",
      handler(_options, bundle) {
        const entry = bundle["help.html"];
        if (!entry || entry.type !== "asset") this.error("Missing built help.html");

        const paths = ["index.html", "404.html", "help/index.html"];
        for (const { locale, groups } of [en, ms, zh]) {
          paths.push(`help/${locale}/index.html`);
          for (const { articles } of groups) {
            for (const { id } of articles) paths.push(`help/${locale}/${id}/index.html`);
          }
        }
        for (const fileName of paths) {
          this.emitFile({ type: "asset", fileName, source: entry.source });
        }
      },
    },
  }],
});
