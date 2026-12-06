import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  server: {
    // Vite serves only web/ by default; the contract test imports the shared
    // request table from api/testdata. Without this it passes only from
    // Vitest's transform cache, and fails on a clean clone or any edit.
    fs: {
      allow: [
        import.meta.dirname,
        path.resolve(import.meta.dirname, "../api/testdata"),
      ],
    },
    proxy: {
      "/api": "http://localhost:8080",
      "/livez": "http://localhost:8080",
      "/readyz": "http://localhost:8080",
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test-setup.ts"],
    globals: false,
  },
});
