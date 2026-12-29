import { writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { defineConfig, type Plugin } from "vite";

// Vite empties dist on every build. Put .gitkeep back so the committed
// placeholder survives and `go build` keeps working on a fresh clone.
const keepGitkeep: Plugin = {
  name: "keep-gitkeep",
  closeBundle() {
    writeFileSync(new URL("./dist/.gitkeep", import.meta.url), "");
  },
};

export default defineConfig({
  base: "./",
  plugins: [keepGitkeep],
  build: {
    outDir: "dist",
    emptyOutDir: true,
    assetsInlineLimit: 0, // the relay's rules for browsers have no data: in them
    rollupOptions: {
      input: {
        overlay: fileURLToPath(new URL("./index.html", import.meta.url)),
        emotes: fileURLToPath(new URL("./emotes.html", import.meta.url)),
        panel: fileURLToPath(new URL("./panel.html", import.meta.url)),
        front: fileURLToPath(new URL("./front.html", import.meta.url)),
        lost: fileURLToPath(new URL("./lost.html", import.meta.url)),
        settings: fileURLToPath(new URL("./settings.html", import.meta.url)),
      },
    },
  },
});
