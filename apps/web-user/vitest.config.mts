import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url))
    }
  },
  test: {
    fileParallelism: false,
    // Ticket suites use different auth mocks. Never share their module caches.
    isolate: true,
    maxWorkers: 1
  }
});
