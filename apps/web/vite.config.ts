import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

// Runtime assets (GLB, manifest, terrain) live in the repo-level assets/runtime
// directory and are served from the site root. AssetManifest paths are
// "assets/runtime/<path>", which the scene maps to "<base><path>".
const runtimeAssets = fileURLToPath(new URL("../../assets/runtime", import.meta.url));
// The live page calls its own origin's /v1 API; in development that is the runtime
// (SYMBIOS_ADDR's default), overridable with SYMBIOS_RUNTIME_URL.
const runtime = process.env.SYMBIOS_RUNTIME_URL ?? "http://127.0.0.1:8080";

export default defineConfig({
  publicDir: runtimeAssets,
  server: { host: "127.0.0.1", port: 5173, strictPort: true, proxy: { "/v1": runtime } },
  preview: { host: "127.0.0.1", port: 4173, strictPort: true, proxy: { "/v1": runtime } },
  build: {
    target: "es2024",
    sourcemap: true,
    chunkSizeWarningLimit: 900,
    rolldownOptions: {
      output: {
        codeSplitting: { groups: [{ name: "three", test: /\/node_modules\/three\// }] },
      },
    },
  },
  test: {
    environment: "node",
    include: ["src/**/*.test.ts", "test/**/*.test.ts"],
  },
});
