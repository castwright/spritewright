import { writeFileSync } from "node:fs";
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
  build: { outDir: "dist", emptyOutDir: true },
});
