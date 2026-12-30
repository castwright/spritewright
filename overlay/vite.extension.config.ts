import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

// The Twitch extension's pages, on their own so `spritewright extension` can zip
// them. Twitch reviews what's in there and wants to be able to read it, so
// nothing's minified.
export default defineConfig({
  base: "./",
  build: {
    outDir: "dist/extension",
    emptyOutDir: true,
    minify: false,
    cssMinify: false,
    modulePreload: { polyfill: false },
    rollupOptions: {
      input: ["./extension.html", "./config.html"].map((page) => fileURLToPath(new URL(page, import.meta.url))),
    },
  },
});
