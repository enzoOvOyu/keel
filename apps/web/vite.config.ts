import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { fileURLToPath, URL } from "node:url";

const clientPort = process.env.KEEL_VITE_CLIENT_PORT;

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
      "@keel/ui": fileURLToPath(
        new URL("../../packages/ui/src", import.meta.url),
      ),
    },
  },
  server: {
    host: "0.0.0.0",
    watch: { ignored: ["**/.cache/**"] },
    allowedHosts: true,
    port: 5173,
    ws: clientPort ? { clientPort: Number(clientPort) } : undefined,
    proxy: {
      "/api": {
        target: process.env.API_PROXY_TARGET || "http://localhost:8082",
        changeOrigin: false,
      },
    },
  },
});
