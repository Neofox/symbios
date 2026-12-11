import { mergeConfig } from "vite";
import base from "../../../vite.config.ts";

// Opt in to the experiment endpoint only on the lab dev server. Match it
// before /v1 so the ordinary observer still reaches the regular runtime.
export default mergeConfig({
  define: { __LAB_VIEWER__: "true" },
  server: {
    proxy: {
      "/v1/lab/": { target: process.env.SYMBIOS_LAB_URL ?? "http://127.0.0.1:8091", ws: true, changeOrigin: false },
    },
  },
}, base);
