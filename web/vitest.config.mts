import { resolve } from "node:path";
import { defineConfig } from "vitest/config";

export default defineConfig({
  esbuild: { jsx: "automatic" },
  cacheDir: resolve("./node_modules/.vitest"),
  resolve: {
    alias: {
      "@": resolve("./src/spa"),
    },
  },
  test: {
    root: resolve("./src"),
    environment: "node",
    include: ["**/*.test.ts", "**/*.test.tsx"],
    coverage: {
      provider: "v8",
      reportsDirectory: resolve("./node_modules/.vitest-coverage"),
      include: ["spa/**/*.ts", "spa/**/*.tsx"],
      exclude: ["**/*.test.ts", "**/*.test.tsx", "spa/api/schema.d.ts"],
    },
  },
});
