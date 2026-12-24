import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// In development the API runs on :8080 (override with API_PROXY_TARGET if that port is taken). Proxying keeps requests same-origin,
// so no CORS configuration is needed locally.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      "/api": { target: process.env.API_PROXY_TARGET ?? "http://localhost:8080", ws: true },
    },
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    globals: true,
    // Rendering whole pages in jsdom is slow when every file runs in parallel; the defaults (5 s per test) produced
    // timeouts on a busy machine without any real defect.
    testTimeout: 20000,
  },
});
