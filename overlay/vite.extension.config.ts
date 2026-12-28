import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

// The Twitch extension's page, on its own so `spritewright extension` can zip
// it. Twitch reviews what's in there and wants to be able to read it, so
// nothing's minified.
export default defineConfig({
  base: "./",
  build: {
    outDir: "dist/extension",
    emptyOutDir: true,
    minify: false,
    cssMinify: false,
    modulePreload: { polyfill: false },
    rollupOptions: { input: fileURLToPath(new URL("./extension.html", import.meta.url)) },
  },
});
