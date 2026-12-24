import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

// Runtime assets (GLB, manifest, terrain) live in the repo-level assets/runtime
// directory and are served from the site root. AssetManifest paths are
// "assets/runtime/<path>", which the scene maps to "<base><path>".
const runtimeAssets = fileURLToPath(new URL("../../assets/runtime", import.meta.url));
// The live page calls its own origin's /v1 API; in development that is the runtime
// (SYMBIOS_ADDR's default), overridable with SYMBIOS_RUNTIME_URL.
const runtime = process.env.SYMBIOS_RUNTIME_URL ?? "http://127.0.0.1:8080";
// The stream is a WebSocket, so the proxy upgrades. changeOrigin stays off: the runtime accepts an
// upgrade only when the browser's Origin names the request's Host, and the page's own host (the
// proxy's) is what both must say. rewriteWsOrigin would instead let any page read the stream.
// A visitor's letter is a POST that the proxy hands on as it came. The runtime takes it only from its own
// origin, and reads that from Sec-Fetch-Site, or from Origin and Host, so none of the three may be rewritten.
const api = { target: runtime, ws: true, changeOrigin: false };
// The names under which the built viewer (`vite preview`) is served to the owner's other devices, for
// example through Tailscale. The runtime takes letters there too. The development server stays at home.
const allowedHosts = (process.env.SYMBIOS_VIEWER_HOSTS ?? "").split(/[\s,]+/).filter(Boolean);

export default defineConfig({
  publicDir: runtimeAssets,
  server: { host: "127.0.0.1", port: 5173, strictPort: true, proxy: { "/v1": api } },
  preview: { host: "127.0.0.1", port: 4173, strictPort: true, proxy: { "/v1": api }, allowedHosts },
  build: {
    target: "es2024",
    sourcemap: true,
    chunkSizeWarningLimit: 1050,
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
