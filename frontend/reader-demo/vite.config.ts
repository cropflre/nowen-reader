import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

const local = (path: string) => fileURLToPath(new URL(path, import.meta.url));

export default defineConfig({
  root: local("./"),
  publicDir: false,
  resolve: { alias: { "@": local("../src") } },
  esbuild: { jsx: "automatic" },
  build: {
    outDir: local("../../dist/reader-demo"),
    emptyOutDir: true,
  },
});
