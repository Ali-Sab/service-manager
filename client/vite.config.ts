import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  base: "/services/",
  server: {
    port: 5175,
    proxy: {
      "/services/api": { target: "http://localhost:8082", rewrite: path => path.replace(/^\/services/, "") },
      "/services/oauth": { target: "http://localhost:8082", rewrite: path => path.replace(/^\/services/, "") },
    },
  },
  build: {
    outDir: "dist",
  },
});
